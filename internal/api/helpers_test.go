package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/empus/dockarr/internal/store/sqlite"
)

// testClient calls a test server with a cookie jar, like a browser would.
type testClient struct {
	t   *testing.T
	c   *http.Client
	url string
}

func newTestClient(t *testing.T, h http.Handler) *testClient {
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	return &testClient{t: t, c: &http.Client{Jar: jar}, url: ts.URL}
}

// call sends body as JSON (none when nil) and fails the test unless the
// status is want.
func (tc *testClient) call(method, path string, body any, want int) json.RawMessage {
	tc.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, tc.url+path, r)
	req.Header.Set("Content-Type", "application/json")
	res, err := tc.c.Do(req)
	if err != nil {
		tc.t.Fatal(err)
	}
	defer res.Body.Close()
	var out json.RawMessage
	json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != want {
		tc.t.Fatalf("%s %s: got %d, want %d: %s", method, path, res.StatusCode, want, out)
	}
	return out
}

// signIn creates the first admin. Test servers have no setup code.
func (tc *testClient) signIn() {
	tc.call("POST", "/api/auth/setup", map[string]string{"username": "admin", "password": "long-enough-pw", "setupCode": ""}, 200)
}

func openStore(t *testing.T) *sqlite.Store {
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}
