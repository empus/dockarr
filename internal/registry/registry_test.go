package registry

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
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
