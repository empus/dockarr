package api

import (
	"encoding/json"
	"strings"
	"testing"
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
