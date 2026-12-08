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

func TestAuthFlow(t *testing.T) {
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ts := httptest.NewServer(New(Deps{Store: st, SetupCode: "0a1b2c3d4e5f"}).Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	post := func(path, body string) int {
		res, err := c.Post(ts.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	get := func(path string) int {
		res, err := c.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	creds := `{"username":"admin","password":"long-enough-pw","setupCode":" 0A1B2C3D4E5F "}`
	if code := get("/api/containers"); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated containers: got %d", code)
	}
	if code := post("/api/auth/passkey/begin", ""); code != http.StatusServiceUnavailable {
		t.Fatalf("passkeys without DOCKARR_URL: got %d", code)
	}
	if code := post("/api/auth/setup", `{"username":"admin","password":"long-enough-pw","setupCode":"000000000000"}`); code != http.StatusForbidden {
		t.Fatalf("setup with the wrong code: got %d", code)
	}
	cross, _ := http.NewRequest("POST", ts.URL+"/api/auth/setup", strings.NewReader(creds))
	cross.Header.Set("Content-Type", "application/json")
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if res, err := c.Do(cross); err != nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin setup: got %v, %v", res, err)
	}
	if code := post("/api/auth/setup", creds); code != http.StatusOK {
		t.Fatalf("setup: got %d", code)
	}
	if code := post("/api/auth/setup", creds); code != http.StatusConflict {
		t.Fatalf("second setup: got %d", code)
	}
	if code := post("/api/auth/logout", ""); code != http.StatusNoContent {
		t.Fatalf("logout: got %d", code)
	}
	if code := post("/api/auth/logout", ""); code != http.StatusUnauthorized {
		t.Fatalf("logout after logout: got %d", code)
	}
	if code := post("/api/auth/login", `{"username":"admin","password":"wrong-password"}`); code != http.StatusUnauthorized {
		t.Fatalf("bad login: got %d", code)
	}
	if code := post("/api/auth/login", `{"username":"admin","password":"long-enough-pw"}`); code != http.StatusOK {
		t.Fatalf("login: got %d", code)
	}
	res, err := c.Get(ts.URL + "/api/auth/status")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var status struct {
		SetupRequired bool      `json:"setupRequired"`
		User          *UserInfo `json:"user"`
	}
	if err := json.NewDecoder(res.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if status.SetupRequired || status.User == nil || status.User.Username != "admin" {
		t.Fatalf("unexpected status after login: %+v", status)
	}
}
