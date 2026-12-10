package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/auth"
	"github.com/empus/dockarr/internal/store"
)

// Every operation says who may call it, so a new endpoint can't forget.
// Public operations and the account's own actions a viewer may take are
// listed here, so widening either is a deliberate change.
func TestEveryOperationDeclaresAccess(t *testing.T) {
	wantPublic := []string{"auth-login", "auth-setup", "auth-status", "passkey-login-begin", "passkey-login-finish"}
	viewerWrites := []string{"auth-logout", "auth-password", "auth-signout-others", "create-passkey", "delete-passkey", "passkey-register-begin", "see-events"}
	var open []string
	n := 0
	for path, item := range New(Deps{}).OpenAPI().Paths {
		for method, op := range map[string]*huma.Operation{"GET": item.Get, "POST": item.Post, "PUT": item.Put, "PATCH": item.Patch, "DELETE": item.Delete} {
			if op == nil {
				continue
			}
			n++
			a, ok := op.Metadata[accessKey].(access)
			switch {
			case !ok:
				t.Errorf("%s %s (%s) declares no access: register it with register()", method, path, op.OperationID)
			case a == public:
				open = append(open, op.OperationID)
			case a == viewer && method != "GET" && !slices.Contains(viewerWrites, op.OperationID):
				t.Errorf("%s %s (%s) lets a viewer change something", method, path, op.OperationID)
			}
		}
	}
	slices.Sort(open)
	if !slices.Equal(open, wantPublic) {
		t.Errorf("public operations = %v, want %v", open, wantPublic)
	}
	if n < 70 {
		t.Errorf("walked only %d operations", n)
	}
}

// Each role reaches what it may and gets 403 elsewhere. Allowed calls carry
// invalid input, so they stop at validation (422) after the role check and
// never reach a handler.
func TestRoleMatrix(t *testing.T) {
	st := openStore(t)
	h := New(Deps{Store: st}).Handler()
	adm := newTestClient(t, h)
	adm.signIn()
	clients := map[string]*testClient{"admin": adm}
	for _, role := range []string{"operator", "viewer"} {
		raw := adm.call("POST", "/api/users", map[string]string{"username": role + "1", "role": role}, 201)
		var out struct{ Password string }
		json.Unmarshal(raw, &out)
		c := newTestClient(t, h)
		c.call("POST", "/api/auth/login", map[string]string{"username": role + "1", "password": out.Password}, 200)
		clients[role] = c
	}

	cases := []struct {
		method, path string
		body         any
		need         string // least role allowed
	}{
		{"GET", "/api/passkeys", nil, "viewer"},
		{"PUT", "/api/auth/password", map[string]string{}, "viewer"},
		{"POST", "/api/requests/0/approve", nil, "operator"},
		{"POST", "/api/requests/0/decline", nil, "operator"},
		{"POST", "/api/requests/0/retry", nil, "operator"},
		{"DELETE", "/api/requests/0", nil, "operator"},
		{"POST", "/api/downloads/pause", map[string]string{}, "operator"},
		{"POST", "/api/downloads/remove", map[string]string{}, "operator"},
		{"POST", "/api/downloads/import", map[string]string{}, "operator"},
		{"POST", "/api/downloads/reject", map[string]string{}, "operator"},
		{"POST", "/api/downloads/search", map[string]string{"app": "nope"}, "operator"},
		{"POST", "/api/containers/x/explode", nil, "operator"},
		{"POST", "/api/setup/steps/BAD/check", nil, "operator"},
		{"POST", "/api/backups/run", map[string]any{"apps": "x"}, "operator"},
		{"POST", "/api/stack/apply", map[string]any{"services": "x"}, "admin"},
		{"PUT", "/api/stack/global", map[string]any{"values": 1}, "admin"},
		{"PUT", "/api/stack/services/x", map[string]any{"enabled": "x"}, "admin"},
		{"POST", "/api/setup/steps/BAD/deploy", nil, "admin"},
		{"PUT", "/api/setup/steps/BAD", map[string]any{}, "admin"},
		{"POST", "/api/backups/restore", map[string]string{}, "admin"},
		{"POST", "/api/updates/BAD/update", map[string]string{}, "admin"},
		{"POST", "/api/updates/self", map[string]string{"tag": "latest"}, "admin"},
		{"POST", "/api/indexers", map[string]any{}, "admin"},
		{"POST", "/api/livetv/sources", map[string]any{}, "admin"},
		{"POST", "/api/users", map[string]string{}, "admin"},
		{"PUT", "/api/users/0/role", map[string]string{}, "admin"},
		{"DELETE", "/api/users/0", nil, "admin"},
		{"POST", "/api/events/0/dismiss", nil, "operator"},
	}
	rank := map[string]int{"viewer": 1, "operator": 2, "admin": 3}
	for _, tc := range cases {
		for role, c := range clients {
			want := http.StatusForbidden
			if rank[role] >= rank[tc.need] {
				want = http.StatusUnprocessableEntity
				if tc.method == "GET" {
					want = http.StatusOK
				}
			}
			t.Run(role+" "+tc.method+" "+tc.path, func(t *testing.T) {
				c.t = t
				c.call(tc.method, tc.path, tc.body, want)
			})
		}
	}
	adm.t = t
	adm.call("GET", "/api/users", nil, 200)
	clients["operator"].call("GET", "/api/users", nil, 403)
	clients["viewer"].call("GET", "/api/stream/logs/sonarr", nil, 403) // logs can hold keys and addresses
	clients["viewer"].call("GET", "/api/stream/logs", nil, 403)
	clients["operator"].call("GET", "/api/stream/logs?apps=../etc", nil, 422)

	var status struct{ User UserInfo }
	json.Unmarshal(clients["viewer"].call("GET", "/api/auth/status", nil, 200), &status)
	if status.User.Role != "viewer" {
		t.Errorf("status role = %q, want viewer", status.User.Role)
	}
}

// Plain handlers (SSE streams, images) check the role too; an account with an
// unknown role may do nothing.
func TestRequireRole(t *testing.T) {
	st := openStore(t)
	s := New(Deps{Store: st})
	ctx := t.Context()
	h := s.requireRole(viewer, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for role, want := range map[string]int{"": http.StatusUnauthorized, "viewer": 204, "operator": 204, "admin": 204, "guest": 403} {
		req := httptest.NewRequest("GET", "/api/stream/stats", nil)
		if role != "" {
			id, err := st.CreateUser(ctx, "u-"+role, "x", role)
			if err != nil {
				t.Fatal(err)
			}
			token, hash, _ := auth.NewToken()
			st.CreateSession(ctx, hash, id, time.Now().Add(time.Hour))
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("role %q: got %d, want %d", role, rec.Code, want)
		}
	}
	if levelOf(store.User{Role: "guest"}) != 0 {
		t.Error("an unknown role has access")
	}
}
