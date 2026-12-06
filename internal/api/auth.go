package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/auth"
	"github.com/empus/dockarr/internal/store"
)

const (
	sessionCookie = "dockarr_session"
	sessionTTL    = 30 * 24 * time.Hour
)

type (
	ctxKey        struct{}
	remoteAddrKey struct{}
)

// UserInfo is the public view of an account.
type UserInfo struct {
	Username string `json:"username"`
	Role     string `json:"role" enum:"admin"`
}

type credentials struct {
	Body struct {
		Username string `json:"username" minLength:"3" maxLength:"64" pattern:"^[A-Za-z0-9._-]+$"`
		Password string `json:"password" minLength:"10" maxLength:"256"`
	}
}

type cookieOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

type sessionOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"` // huma ignores headers on embedded structs
	Body      UserInfo
}

type statusOutput struct {
	Body struct {
		SetupRequired bool      `json:"setupRequired" doc:"True until the first admin account exists"`
		Passkeys      bool      `json:"passkeys" doc:"Passkey sign-in is available at this address"`
		User          *UserInfo `json:"user,omitempty"`
	}
}

func (s *Server) registerAuth() {
	tags := []string{"auth"}

	huma.Register(s.api, huma.Operation{
		OperationID: "auth-status", Method: http.MethodGet, Path: "/api/auth/status", Tags: tags,
		Summary: "Whether setup is needed and who is signed in",
	}, func(ctx context.Context, _ *struct{}) (*statusOutput, error) {
		n, err := s.Store.CountUsers(ctx)
		if err != nil {
			return nil, err
		}
		out := &statusOutput{}
		out.Body.SetupRequired = n == 0
		out.Body.Passkeys = s.Passkeys != nil
		if u, ok := userFrom(ctx); ok {
			out.Body.User = &UserInfo{Username: u.Username, Role: u.Role}
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "auth-setup", Method: http.MethodPost, Path: "/api/auth/setup", Tags: tags,
		Summary: "Create the first admin account (first run only)", Errors: []int{409},
	}, func(ctx context.Context, in *credentials) (*sessionOutput, error) {
		hash, err := auth.HashPassword(in.Body.Password)
		if err != nil {
			return nil, err
		}
		id, err := s.Store.CreateFirstAdmin(ctx, in.Body.Username, hash)
		if errors.Is(err, store.ErrSetupDone) {
			return nil, huma.Error409Conflict("setup has already been completed")
		}
		if err != nil {
			return nil, err
		}
		return s.startSession(ctx, store.User{ID: id, Username: in.Body.Username, Role: "admin"})
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "auth-login", Method: http.MethodPost, Path: "/api/auth/login", Tags: tags,
		Summary: "Sign in", Errors: []int{401, 429},
	}, func(ctx context.Context, in *credentials) (*sessionOutput, error) {
		ip := clientIP(ctx)
		if !s.limiter.Allowed(ip) {
			return nil, huma.Error429TooManyRequests("too many failed attempts, try again later")
		}
		u, err := s.Store.UserByUsername(ctx, in.Body.Username)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		ok := false
		if err == nil {
			ok, _ = auth.VerifyPassword(in.Body.Password, u.PasswordHash)
		}
		if !ok {
			s.limiter.Fail(ip)
			return nil, huma.Error401Unauthorized("invalid username or password")
		}
		s.limiter.Reset(ip)
		return s.startSession(ctx, u)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "auth-logout", Method: http.MethodPost, Path: "/api/auth/logout", Tags: tags,
		Summary: "Sign out", Security: secured, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		Session http.Cookie `cookie:"dockarr_session"`
	}) (*cookieOutput, error) {
		if err := s.Store.DeleteSession(ctx, auth.HashToken(in.Session.Value)); err != nil {
			return nil, err
		}
		return &cookieOutput{SetCookie: s.cookie("", -1)}, nil
	})
}

func (s *Server) startSession(ctx context.Context, u store.User) (*sessionOutput, error) {
	token, hash, err := auth.NewToken()
	if err != nil {
		return nil, err
	}
	if err := s.Store.CreateSession(ctx, hash, u.ID, time.Now().Add(sessionTTL)); err != nil {
		return nil, err
	}
	return &sessionOutput{
		SetCookie: s.cookie(token, int(sessionTTL.Seconds())),
		Body:      UserInfo{Username: u.Username, Role: u.Role},
	}, nil
}

func (s *Server) cookie(value string, maxAge int) http.Cookie {
	return http.Cookie{
		Name: sessionCookie, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: s.Config.SecureCookies,
	}
}

// lookupUser resolves a session cookie to its user, if valid.
func (s *Server) lookupUser(ctx context.Context, c *http.Cookie) (store.User, bool) {
	if c == nil || c.Value == "" {
		return store.User{}, false
	}
	u, err := s.Store.SessionUser(ctx, auth.HashToken(c.Value))
	return u, err == nil
}

// sessionMiddleware attaches the signed-in user and enforces secured operations.
func (s *Server) sessionMiddleware(ctx huma.Context, next func(huma.Context)) {
	ctx = huma.WithValue(ctx, remoteAddrKey{}, ctx.RemoteAddr())
	c, _ := huma.ReadCookie(ctx, sessionCookie)
	if u, ok := s.lookupUser(ctx.Context(), c); ok {
		ctx = huma.WithValue(ctx, ctxKey{}, u)
	} else if slices.ContainsFunc(ctx.Operation().Security, func(m map[string][]string) bool {
		_, ok := m[securityScheme]
		return ok
	}) {
		huma.WriteErr(s.api, ctx, http.StatusUnauthorized, "sign in required")
		return
	}
	next(ctx)
}

// requireUser guards plain net/http handlers (SSE streams).
func (s *Server) requireUser(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := r.Cookie(sessionCookie)
		if _, ok := s.lookupUser(r.Context(), c); !ok {
			http.Error(w, "sign in required", http.StatusUnauthorized)
			return
		}
		h(w, r)
	})
}

func userFrom(ctx context.Context) (store.User, bool) {
	u, ok := ctx.Value(ctxKey{}).(store.User)
	return u, ok
}

// clientIP is the remote IP without port. dockarr is LAN-only and not meant to
// sit behind a proxy, so X-Forwarded-For is deliberately ignored.
func clientIP(ctx context.Context) string {
	if r, ok := ctx.Value(remoteAddrKey{}).(string); ok {
		if host, _, err := net.SplitHostPort(r); err == nil {
			return host
		}
		return r
	}
	return "unknown"
}
