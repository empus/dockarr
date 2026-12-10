package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/store/sqlite"
)

// Changing the password needs the current one, keeps this session and signs
// out the others; signing out the others keeps this one too.
func TestChangePassword(t *testing.T) {
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ts := httptest.NewServer(New(Deps{Store: st}).Handler())
	defer ts.Close()

	browser := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar}
	}
	call := func(c *http.Client, method, path, body string) int {
		req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	signedIn := func(c *http.Client) bool {
		res, err := c.Get(ts.URL + "/api/auth/status")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var st struct{ User *UserInfo }
		json.NewDecoder(res.Body).Decode(&st)
		return st.User != nil
	}
	a, b, other := browser(), browser(), browser()
	if code := call(a, "POST", "/api/auth/setup", `{"username":"admin","password":"first-password","setupCode":""}`); code != 200 {
		t.Fatalf("setup: %d", code)
	}
	for _, c := range []*http.Client{b, other} {
		if code := call(c, "POST", "/api/auth/login", `{"username":"admin","password":"first-password"}`); code != 200 {
			t.Fatalf("login: %d", code)
		}
	}

	if code := call(a, "PUT", "/api/auth/password", `{"current":"wrong-password","new":"second-password"}`); code != http.StatusForbidden {
		t.Fatalf("wrong current password: %d", code)
	}
	if code := call(a, "PUT", "/api/auth/password", `{"current":"first-password","new":"short"}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("short new password: %d", code)
	}
	if code := call(a, "PUT", "/api/auth/password", `{"current":"first-password","new":"second-password"}`); code != http.StatusNoContent {
		t.Fatalf("change password: %d", code)
	}
	if !signedIn(a) {
		t.Fatal("the session that changed the password was signed out")
	}
	if signedIn(b) {
		t.Fatal("another session survived the change")
	}
	if code := call(b, "POST", "/api/auth/login", `{"username":"admin","password":"first-password"}`); code != http.StatusUnauthorized {
		t.Fatalf("old password still works: %d", code)
	}
	if code := call(b, "POST", "/api/auth/login", `{"username":"admin","password":"second-password"}`); code != 200 {
		t.Fatalf("new password: %d", code)
	}

	if code := call(a, "POST", "/api/auth/signout-others", ""); code != 200 {
		t.Fatalf("sign out others: %d", code)
	}
	if signedIn(b) {
		t.Fatal("another session survived sign out others")
	}
	if !signedIn(a) {
		t.Fatal("sign out others signed this session out")
	}
	if code := call(other, "PUT", "/api/auth/password", `{"current":"second-password","new":"third-password"}`); code != http.StatusUnauthorized {
		t.Fatalf("signed-out session changed the password: %d", code)
	}
}
