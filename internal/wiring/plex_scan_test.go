package wiring

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/empus/dockarr/internal/plex"
)

func TestPlexFolder(t *testing.T) {
	sections := []plex.Section{
		{Key: "1", Type: "show", Locations: []plex.Location{{Path: "/data/tv"}}},
		{Key: "2", Type: "movie", Locations: []plex.Location{{Path: "/data/movies"}}},
	}
	if s, where, ok := plexFolder(sections, "movie", "/data/movies/Finding Nemo (2003)"); !ok || s != "2" || where != "/data/movies/Finding Nemo (2003)" {
		t.Errorf("same paths: %q %q %v", s, where, ok)
	}
	// A Plex outside the stack mounts the share elsewhere.
	other := []plex.Section{{Key: "5", Type: "movie", Locations: []plex.Location{{Path: "/mnt/nas/Movies/"}}}}
	if s, where, ok := plexFolder(other, "movie", "/data/movies/Up (2009)"); !ok || s != "5" || where != "/mnt/nas/Movies/Up (2009)" {
		t.Errorf("mapped: %q %q %v", s, where, ok)
	}
	if _, _, ok := plexFolder(sections[:1], "movie", "/data/movies/Up (2009)"); ok {
		t.Error("matched without a Movies library")
	}
}

// An approved request that Radarr already has a file for, but Plex doesn't
// show, gets its folder scanned once; one Radarr has no file for doesn't.
func TestScanWaiting(t *testing.T) {
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	var mu sync.Mutex
	var scans []string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/request", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":[{"media":{"mediaType":"movie","tmdbId":12,"status":3}},{"media":{"mediaType":"movie","tmdbId":13,"status":3}},{"media":{"mediaType":"movie","tmdbId":14,"status":5}}]}`))
	})
	mux.HandleFunc("/api/v3/movie", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("tmdbId") {
		case "12":
			w.Write([]byte(`[{"title":"Finding Nemo","path":"/data/movies/Finding Nemo (2003)","hasFile":true}]`))
		case "13":
			w.Write([]byte(`[{"title":"Up","path":"/data/movies/Up (2009)","hasFile":false}]`))
		default:
			t.Errorf("looked up %s", r.URL)
		}
	})
	mux.HandleFunc("/library/sections", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"MediaContainer":{"Directory":[{"key":"2","type":"movie","Location":[{"path":"/data/movies"}]}]}}`))
	})
	mux.HandleFunc("/library/sections/2/refresh", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		scans = append(scans, r.URL.Query().Get("path"))
		mu.Unlock()
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	on := true
	stk.UpdateService(ctx, "seerr", &on, map[string]string{"port_5055": port(srv)})
	stk.UpdateService(ctx, "radarr", &on, map[string]string{"port_7878": port(srv)})
	stk.UpdateGlobal(ctx, map[string]string{"plex_host": "127.0.0.1", "plex_port": port(srv)})

	var notes []string
	note := func(app, msg string, ok bool) { notes = append(notes, app+": "+msg) }
	for range 2 { // the second round is too soon to look again
		r, _ := w.start(ctx, nil)
		r.scanWaiting(ctx, note)
	}
	if strings.Join(scans, ",") != "/data/movies/Finding Nemo (2003)" {
		t.Errorf("scanned %q", scans)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "Finding Nemo: Radarr had it on disk") {
		t.Errorf("notes: %q", notes)
	}
}
