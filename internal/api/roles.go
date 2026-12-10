package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/store"
)

// access is the least an operation needs. Higher levels include the lower.
type access int

const (
	public   access = iota // no sign-in (status, setup, sign-in)
	viewer                 // any signed-in account: read, and manage their own account
	operator               // day-to-day actions: requests, downloads, start/stop, checks, backups
	admin                  // configuration, updates, restores, DNS, and users
)

var levels = map[string]access{store.RoleViewer: viewer, store.RoleOperator: operator, store.RoleAdmin: admin}

// accessKey holds an operation's access in huma.Operation.Metadata.
const accessKey = "access"

// levelOf is what an account may do. An unknown role may do nothing.
func levelOf(u store.User) access { return levels[u.Role] }

// register adds an operation that needs at least need. Every operation goes
// through here, so none can forget to say who may call it
// (TestEveryOperationDeclaresAccess checks).
func register[I, O any](s *Server, need access, op huma.Operation, h func(context.Context, *I) (*O, error)) {
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[accessKey] = need
	if need > public {
		op.Security = secured
	}
	huma.Register(s.api, op, h)
}

// needs is what op requires. An operation registered without one needs admin,
// so a mistake fails closed.
func needs(op *huma.Operation) access {
	if a, ok := op.Metadata[accessKey].(access); ok {
		return a
	}
	return admin
}

// allowed answers 401 or 403 when u (if signed in) can't do what need asks.
func allowed(u store.User, signedIn bool, need access) (int, string) {
	switch {
	case need == public:
	case !signedIn:
		return http.StatusUnauthorized, "sign in required"
	case levelOf(u) < need:
		return http.StatusForbidden, "your role can't do this"
	}
	return 0, ""
}

// requireRole guards plain net/http handlers (SSE streams, images).
func (s *Server) requireRole(need access, h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := r.Cookie(sessionCookie)
		u, ok := s.lookupUser(r.Context(), c)
		if code, msg := allowed(u, ok, need); code != 0 {
			http.Error(w, msg, code)
			return
		}
		h(w, r)
	})
}
