package api

import (
	"encoding/json"
	"strconv"
	"testing"
)

// An admin adds, changes, resets and removes accounts. Role changes and
// resets sign the account out everywhere; the last admin and the admin
// themselves are protected.
func TestManageUsers(t *testing.T) {
	st := openStore(t)
	h := New(Deps{Store: st}).Handler()
	adm := newTestClient(t, h)
	adm.signIn()

	type created struct {
		User     AccountView
		Password string
	}
	add := func(name, role string) created {
		var c created
		json.Unmarshal(adm.call("POST", "/api/users", map[string]string{"username": name, "role": role}, 201), &c)
		if c.User.Username != name || c.User.Role != role || len(c.Password) < 16 {
			t.Fatalf("created %+v", c)
		}
		return c
	}
	login := func(name, pw string) *testClient {
		c := newTestClient(t, h)
		c.call("POST", "/api/auth/login", map[string]string{"username": name, "password": pw}, 200)
		return c
	}

	op := add("olive", "operator")
	adm.call("POST", "/api/users", map[string]string{"username": "OLIVE", "role": "viewer"}, 409)
	adm.call("POST", "/api/users", map[string]string{"username": "x", "role": "viewer"}, 422)
	adm.call("POST", "/api/users", map[string]string{"username": "valid", "role": "root"}, 422)
	olive := login("olive", op.Password)

	var list struct{ Users []AccountView }
	json.Unmarshal(adm.call("GET", "/api/users", nil, 200), &list)
	if len(list.Users) != 2 || !list.Users[0].Self || list.Users[1].Self || list.Users[1].Role != "operator" {
		t.Fatalf("users = %+v", list.Users)
	}
	me := list.Users[0].ID
	path := func(id int64, rest string) string { return "/api/users/" + strconv.FormatInt(id, 10) + rest }

	// A role change signs the account out everywhere.
	adm.call("PUT", path(op.User.ID, "/role"), map[string]string{"role": "viewer"}, 204)
	olive.call("GET", "/api/passkeys", nil, 401)
	olive = login("olive", op.Password)
	olive.call("POST", "/api/requests/0/approve", nil, 403) // now a viewer

	// A reset gives a new password and signs the account out everywhere.
	var reset created
	json.Unmarshal(adm.call("POST", path(op.User.ID, "/password"), nil, 200), &reset)
	olive.call("GET", "/api/passkeys", nil, 401)
	c := newTestClient(t, h)
	c.call("POST", "/api/auth/login", map[string]string{"username": "olive", "password": op.Password}, 401)
	login("olive", reset.Password)

	// The admin can't demote, reset or remove themselves, nor leave no admin.
	adm.call("PUT", path(me, "/role"), map[string]string{"role": "viewer"}, 409)
	adm.call("POST", path(me, "/password"), nil, 409)
	adm.call("DELETE", path(me, ""), nil, 409)
	adm.call("PUT", path(op.User.ID, "/role"), map[string]string{"role": "admin"}, 204)
	olive = login("olive", reset.Password)
	olive.call("PUT", path(me, "/role"), map[string]string{"role": "operator"}, 204)
	olive.call("PUT", path(me, "/role"), map[string]string{"role": "admin"}, 204)
	adm = login("admin", "long-enough-pw") // signed out by the role change
	adm.call("DELETE", path(op.User.ID, ""), nil, 204)
	adm.call("DELETE", path(op.User.ID, ""), nil, 404)
	olive.call("GET", "/api/passkeys", nil, 401)
	adm.call("PUT", path(op.User.ID, "/role"), map[string]string{"role": "viewer"}, 404)
}
