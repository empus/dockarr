package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/store"
)

// A change is recorded with who made it, never its body; only admins see
// the record. Marking events seen clears the unread count.
func TestEventsAudit(t *testing.T) {
	st := openStore(t)
	h := New(Deps{Store: st}).Handler()
	adm := newTestClient(t, h)
	adm.signIn()
	raw := adm.call("POST", "/api/users", map[string]string{"username": "viewer1", "role": "viewer"}, 201)
	var created struct{ Password string }
	json.Unmarshal(raw, &created)
	v := newTestClient(t, h)
	v.call("POST", "/api/auth/login", map[string]string{"username": "viewer1", "password": created.Password}, 200)

	var list []eventView
	json.Unmarshal(adm.call("GET", "/api/events?view=actions", nil, 200), &list)
	if len(list) != 1 || list[0].Kind != "action" || !strings.Contains(list[0].Message, "POST /api/users") || list[0].Actor == "" {
		t.Fatalf("actions = %+v, want the new account", list)
	}
	if strings.Contains(list[0].Message, created.Password) {
		t.Fatal("the audit record holds the request")
	}
	v.call("GET", "/api/events?view=actions", nil, 403)
	v.call("GET", "/api/events?view=open", nil, 200)

	var status eventStatus
	json.Unmarshal(v.call("GET", "/api/events/status", nil, 200), &status)
	if status.Unread != 0 || status.LastID == 0 || len(status.Open) != 0 {
		t.Fatalf("status = %+v", status)
	}
	v.call("POST", "/api/events/seen", map[string]int64{"id": status.LastID}, 204)
	json.Unmarshal(adm.call("GET", "/api/events?view=actions", nil, 200), &list)
	if len(list) != 1 {
		t.Fatalf("actions = %+v, want marking seen not recorded", list)
	}
}

// Each event points to where it's fixed.
func TestFixFor(t *testing.T) {
	ids := map[string]string{"Sonarr": "sonarr"}
	for _, c := range []struct {
		e    store.Event
		want string
	}{
		{store.Event{Source: "checks/domain", App: "Settings", Kind: store.EventProblem}, "settings domain"},
		{store.Event{Source: "backups", App: "Backups", Kind: store.EventProblem}, "backups "},
		{store.Event{Source: "heal", App: "System disk", Kind: store.EventProblem}, "storage "},
		{store.Event{Source: "heal", App: "VPN", Kind: store.EventProblem}, "settings vpn"},
		{store.Event{Source: "health/Sonarr", App: "Sonarr", Kind: store.EventWarning}, "app sonarr"},
		{store.Event{Source: "updates/check", App: "Sonarr", Kind: store.EventWarning}, "apps "},
		{store.Event{Source: "audit", App: "Sonarr", Kind: store.EventAction}, ""},
		{store.Event{Source: "heal", App: "Something", Kind: store.EventProblem}, ""},
	} {
		got := ""
		if f := fixFor(c.e, ids); f != nil {
			got = f.Page + " " + f.Step + f.App
		}
		if got != c.want {
			t.Errorf("fixFor(%s %s) = %q, want %q", c.e.Source, c.e.App, got, c.want)
		}
	}
}
