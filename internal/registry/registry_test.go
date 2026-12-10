package registry

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTags(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			if r.URL.Query().Get("scope") != "repository:linuxserver/sonarr:pull" {
				t.Errorf("scope = %q", r.URL.Query().Get("scope"))
			}
			w.Write([]byte(`{"token":"tok"}`))
		case r.Header.Get("Authorization") != "Bearer tok":
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm="%s/token",service="ghcr.io",scope="repository:linuxserver/sonarr:pull"`, srv.URL))
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/v2/linuxserver/sonarr/tags/list" && r.URL.Query().Get("last") == "":
			w.Header().Set("Link", `</v2/linuxserver/sonarr/tags/list?last=b&n=1000>; rel="next"`)
			w.Write([]byte(`{"tags":["a","b"]}`))
		case r.URL.Path == "/v2/linuxserver/sonarr/tags/list":
			w.Write([]byte(`{"tags":["c"]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), Base: map[string]string{"ghcr.io": srv.URL}}
	tags, err := c.Tags(context.Background(), "lscr.io/linuxserver/sonarr")
	if err != nil || !slices.Equal(tags, []string{"a", "b", "c"}) {
		t.Fatalf("Tags = %v, %v", tags, err)
	}
}

func TestLocate(t *testing.T) {
	c := &Client{}
	for image, want := range map[string][2]string{
		"traefik":                   {"https://registry-1.docker.io", "library/traefik"},
		"qmcgaw/gluetun":            {"https://registry-1.docker.io", "qmcgaw/gluetun"},
		"lscr.io/linuxserver/plex":  {"https://ghcr.io", "linuxserver/plex"},
		"ghcr.io/seerr-team/seerr":  {"https://ghcr.io", "seerr-team/seerr"},
		"registry.example:5000/a/b": {"https://registry.example:5000", "a/b"},
	} {
		if b, r := c.locate(image); b != want[0] || r != want[1] {
			t.Errorf("locate(%s) = %s %s", image, b, r)
		}
	}
}

// A registry that's limiting requests (429) is asked again after a wait;
// one that keeps limiting them gives a plain reason.
func TestTooManyRequests(t *testing.T) {
	defer func(b time.Duration) { backoff = b }(backoff)
	backoff = time.Millisecond
	limited := 2
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if limited > 0 {
			limited--
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"tags":["a"]}`))
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), Base: map[string]string{"ghcr.io": srv.URL}}
	if tags, err := c.Tags(context.Background(), "ghcr.io/x/y"); err != nil || !slices.Equal(tags, []string{"a"}) {
		t.Fatalf("Tags after two 429s = %v, %v", tags, err)
	}
	limited = 10
	if _, err := c.Tags(context.Background(), "ghcr.io/x/y"); err == nil || !strings.Contains(err.Error(), "limiting requests") {
		t.Fatalf("Tags while limited: %v", err)
	}
}
