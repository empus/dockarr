package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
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
	forwardedKey  struct{}
)

// forwarded is what Traefik says about the client: proxyHeader carries the
// key that proves the request came through dockarr's Traefik, and Traefik
// sets X-Real-Ip to the client's address (it replaces any the client sent).
type forwarded struct{ key, ip string }

const proxyHeader = "X-Dockarr-Proxy"

// UserInfo is the public view of an account.
type UserInfo struct {
	Username string `json:"username"`
	Role     string `json:"role" enum:"admin"`
}

type credentials struct {
	Body struct {
		Username string `json:"username" minLength:"3" maxLength:"64" pattern:"^[A-Za-z0-9._-]+$"`
		Password string `json:"password" minLength:"8" maxLength:"256"`
	}
}

type setupInput struct {
	Body struct {
		Username  string `json:"username" minLength:"3" maxLength:"64" pattern:"^[A-Za-z0-9._-]+$"`
		Password  string `json:"password" minLength:"8" maxLength:"256"`
		SetupCode string `json:"setupCode" maxLength:"64" doc:"The one-time code dockarr prints in its log on first run"`
	}
}

type passwordInput struct {
	Session http.Cookie `cookie:"dockarr_session"`
	Body    struct {
		Current string `json:"current" maxLength:"256" doc:"The password in use now"`
		New     string `json:"new" minLength:"8" maxLength:"256"`
	}
}

type signOutOthersOutput struct {
	Body struct {
		Removed int64 `json:"removed" doc:"How many other sessions were signed out"`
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
		Summary: "Create the first admin account (first run only)", Errors: []int{403, 409, 429},
	}, func(ctx context.Context, in *setupInput) (*sessionOutput, error) {
		// Check before hashing, so the open endpoint can't be used to burn CPU.
		if n, err := s.Store.CountUsers(ctx); err != nil {
			return nil, err
		} else if n > 0 {
			return nil, huma.Error409Conflict("setup has already been completed")
		}
		ip := s.clientIP(ctx)
		if !s.limiter.Attempt(ip) {
			return nil, huma.Error429TooManyRequests("too many attempts, try again later")
		}
		if s.SetupCode != "" && subtle.ConstantTimeCompare([]byte(strings.ToLower(strings.TrimSpace(in.Body.SetupCode))), []byte(s.SetupCode)) != 1 {
			return nil, huma.Error403Forbidden("wrong setup code: it's in dockarr's log, and the installer prints it")
		}
		s.limiter.Reset(ip)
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
		if s.SetupCodeFile != "" {
			_ = os.Remove(s.SetupCodeFile) // used up
		}
		return s.startSession(ctx, store.User{ID: id, Username: in.Body.Username, Role: "admin"})
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "auth-login", Method: http.MethodPost, Path: "/api/auth/login", Tags: tags,
		Summary: "Sign in", Errors: []int{401, 429},
	}, func(ctx context.Context, in *credentials) (*sessionOutput, error) {
		ip := s.clientIP(ctx)
		if !s.limiter.Attempt(ip) {
			return nil, huma.Error429TooManyRequests("too many failed attempts, try again later")
		}
		u, err := s.Store.UserByUsername(ctx, in.Body.Username)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		hash := auth.DummyHash() // an unknown name takes as long as a known one
		if err == nil {
			hash = u.PasswordHash
		}
		ok, _ := auth.VerifyPassword(in.Body.Password, hash)
		if !ok || err != nil {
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

// registerAccount registers changing the password and signing out other
// sessions. Both keep the session that asked.
func (s *Server) registerAccount() {
	tags := []string{"auth"}

	huma.Register(s.api, huma.Operation{
		OperationID: "auth-password", Method: http.MethodPut, Path: "/api/auth/password", Tags: tags,
		Summary: "Change your password and sign out your other sessions", Security: secured,
		DefaultStatus: http.StatusNoContent, Errors: []int{403, 429},
	}, func(ctx context.Context, in *passwordInput) (*struct{}, error) {
		u, _ := userFrom(ctx)
		ip := s.clientIP(ctx)
		if !s.limiter.Attempt(ip) {
			return nil, huma.Error429TooManyRequests("too many failed attempts, try again later")
		}
		if ok, _ := auth.VerifyPassword(in.Body.Current, u.PasswordHash); !ok {
			return nil, huma.Error403Forbidden("the current password is wrong")
		}
		s.limiter.Reset(ip)
		hash, err := auth.HashPassword(in.Body.New)
		if err != nil {
			return nil, err
		}
		if err := s.Store.SetPassword(ctx, u.ID, hash); err != nil {
			return nil, err
		}
		if _, err := s.Store.DeleteOtherSessions(ctx, u.ID, auth.HashToken(in.Session.Value)); err != nil {
			return nil, fmt.Errorf("password changed, but signing out other sessions failed: %w", err)
		}
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "auth-signout-others", Method: http.MethodPost, Path: "/api/auth/signout-others", Tags: tags,
		Summary: "Sign out every other session of yours", Security: secured,
	}, func(ctx context.Context, in *struct {
		Session http.Cookie `cookie:"dockarr_session"`
	}) (*signOutOthersOutput, error) {
		u, _ := userFrom(ctx)
		n, err := s.Store.DeleteOtherSessions(ctx, u.ID, auth.HashToken(in.Session.Value))
		if err != nil {
			return nil, err
		}
		out := &signOutOthersOutput{}
		out.Body.Removed = n
		return out, nil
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
	if k := ctx.Header(proxyHeader); k != "" {
		ctx = huma.WithValue(ctx, forwardedKey{}, forwarded{k, ctx.Header("X-Real-Ip")})
	}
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

// clientIP is the client's IP, for throttling sign-ins. Through dockarr's
// Traefik (it sends the stack's proxy key) that's the address Traefik saw;
// otherwise the remote IP without port. X-Forwarded-For alone is ignored,
// since anyone can send it.
func (s *Server) clientIP(ctx context.Context) string {
	if f, ok := ctx.Value(forwardedKey{}).(forwarded); ok && s.Stack != nil {
		if ip := net.ParseIP(f.ip); ip != nil {
			if cfg, err := s.Stack.Config(ctx); err == nil && cfg.Services["traefik"] != nil {
				key := cfg.Services["traefik"].Values["proxy_key"]
				if key != "" && subtle.ConstantTimeCompare([]byte(f.key), []byte(key)) == 1 {
					return ip.String()
				}
			}
		}
	}
	if r, ok := ctx.Value(remoteAddrKey{}).(string); ok {
		if host, _, err := net.SplitHostPort(r); err == nil {
			return host
		}
		return r
	}
	return "unknown"
}
