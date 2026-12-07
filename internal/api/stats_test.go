package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/tautulli"
	"github.com/empus/dockarr/internal/wiring"
)

func TestStatsAPI(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data := map[string]string{
			"get_history":         `{"recordsFiltered":0,"data":[]}`,
			"get_users_table":     `{"data":[]}`,
			"get_home_stats":      `[]`,
			"get_libraries_table": `{"data":[]}`,
			"get_activity":        `{"stream_count":"1","sessions":[{"session_key":"7","friendly_name":"Ann","progress_percent":"40"}]}`,
		}
		cmd := r.URL.Query().Get("cmd")
		if cmd == "pms_image_proxy" {
			if r.URL.Query().Get("img") != "/library/metadata/1/thumb/2" {
				t.Errorf("image query = %s", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("jpeg"))
			return
		}
		_, _ = io.WriteString(w, `{"response":{"result":"success","message":null,"data":`+data[cmd]+`}}`)
	}))
	defer fake.Close()

	s := New(Deps{Store: openStore(t)})
	enabled := true
	s.tautulli = tautulli.New(func(context.Context) (string, string, error) {
		if !enabled {
			return "", "", wiring.ErrDisabled
		}
		return fake.URL, "key", nil
	})
	tc := newTestClient(t, s.Handler())
	tc.call("GET", "/api/stats/activity", nil, 401)
	tc.signIn()

	sum := tc.call("GET", "/api/stats/summary?days=7&tz=Europe/London", nil, 200)
	if !strings.Contains(string(sum), `"granularity":"day"`) {
		t.Errorf("summary = %s", sum)
	}
	if a := tc.call("GET", "/api/stats/activity", nil, 200); !strings.Contains(string(a), `"progress_percent":40`) {
		t.Errorf("activity = %s", a)
	}
	tc.call("GET", "/api/stats/media?days=0", nil, 200)
	tc.call("GET", "/api/stats/history?offset=0&length=25&type=movie", nil, 200)
	tc.call("GET", "/api/stats/summary?start=2026-02-01&end=2026-01-01", nil, 422)
	tc.call("GET", "/api/stats/summary?tz=Nowhere/Land", nil, 422)

	get := func(path string) (int, string) {
		res, err := tc.c.Get(tc.url + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if code, body := get("/api/stats/image?img=/library/metadata/1/thumb/2&w=96&h=144"); code != 200 || body != "jpeg" {
		t.Errorf("image = %d %q", code, body)
	}
	for _, bad := range []string{"img=http://evil/x&w=96&h=144", "img=/library/../x&w=96&h=144", "img=/library/a&w=9999&h=1"} {
		if code, _ := get("/api/stats/image?" + bad); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: got %d, want 422", bad, code)
		}
	}

	enabled = false
	tc.call("GET", "/api/stats/users", nil, 404)
}
