package wiring

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store/sqlite"
)

// fakeBackoff is a Sonarr with qBittorrent and two Prowlarr indexers on
// backoff, or a Prowlarr whose indexer 2 is failing with a bad login.
type fakeBackoff struct {
	mu     sync.Mutex
	tested []string
}

func (f *fakeBackoff) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reply := func(v any) { json.NewEncoder(w).Encode(v) }
	indexer := func(id int, name string) map[string]any {
		return map[string]any{"id": id, "name": name, "fields": []any{map[string]any{"name": "baseUrl", "value": "http://prowlarr:9696/" + string(rune('0'+id)) + "/"}}}
	}
	switch r.URL.Path {
	case "/api/v3/health":
		reply([]map[string]string{
			{"source": "DownloadClientStatusCheck", "message": "Download clients are unavailable due to failures: qBittorrent"},
			{"source": "IndexerStatusCheck", "message": "Indexers unavailable due to failures: FileList.io (Prowlarr), Other (Prowlarr)"},
		})
	case "/api/v3/downloadclient":
		reply([]map[string]any{{"id": 1, "name": "qBittorrent", "implementation": "QBittorrent"}})
	case "/api/v3/indexer":
		reply([]any{indexer(1, "FileList.io (Prowlarr)"), indexer(2, "Other (Prowlarr)")})
	case "/api/v3/downloadclient/test", "/api/v3/indexer/test", "/api/v1/indexer/test":
		var p map[string]any
		json.NewDecoder(r.Body).Decode(&p)
		f.tested = append(f.tested, p["name"].(string))
		if strings.HasPrefix(r.URL.Path, "/api/v1") {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`[{"propertyName":"","errorMessage":"Unable to connect to indexer. Forbidden"}]`))
		}
	case "/api/v3/command":
		w.WriteHeader(http.StatusCreated)
	case "/api/v1/indexerstatus":
		reply([]map[string]any{{"indexerId": 2, "disabledTill": "2026-12-08T00:00:00Z"}})
	case "/api/v1/indexer/2":
		reply(map[string]any{"id": 2, "name": "Other"})
	case "/api/v1/log":
		reply(map[string]any{"records": []map[string]any{{"time": time.Now().Add(time.Second).UTC(),
			"message": "HTTP Error - Res: 403.Forbidden\n{\"error\":\"Invalid passkey\"}"}}})
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeBackoff) took() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.tested
	f.tested = nil
	return out
}

func TestHeal(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cat, _ := catalog.Load()
	st, _ := sqlite.Open(ctx, filepath.Join(dir, "t.db"))
	defer st.Close()
	box, _ := secrets.Open(filepath.Join(dir, "secret.key"))
	stk := stack.NewManager(st, box, cat, stack.Paths{Dir: dir, AppData: dir}, noRunner{})
	sonarr, prowlarr := &fakeBackoff{}, &fakeBackoff{}
	for id, f := range map[string]*fakeBackoff{"sonarr": sonarr, "prowlarr": prowlarr} {
		srv := httptest.NewServer(f)
		defer srv.Close()
		mf, _ := cat.Get(id)
		stk.UpdateService(ctx, id, nil, map[string]string{catalog.PortKey(mf.Ports[0]): srv.URL[strings.LastIndex(srv.URL, ":")+1:]})
	}
	off := false
	stk.UpdateService(ctx, "radarr", &off, nil)
	w := New(stk, fakeDocker{})
	w.HostAddr = "127.0.0.1"
	var notes []string
	note := func(app, msg string, ok bool) { notes = append(notes, app+": "+msg) }

	w.Heal(ctx, true, true, note)
	// Sonarr re-tests qBittorrent and FileList, but not Other: it's still failing in Prowlarr.
	if got := strings.Join(sonarr.took(), ","); got != "qBittorrent,FileList.io (Prowlarr)" {
		t.Errorf("Sonarr tested %q", got)
	}
	if got := strings.Join(prowlarr.took(), ","); got != "Other" {
		t.Errorf("Prowlarr tested %q", got)
	}
	if first := notes[0]; !strings.Contains(first, "can't sign in") || !strings.Contains(first, "Invalid passkey") {
		t.Errorf("login failure note = %q", first)
	}

	w.Heal(ctx, true, true, note) // within the intervals: nothing again
	if got := append(sonarr.took(), prowlarr.took()...); len(got) > 0 {
		t.Errorf("tested again too soon: %q", got)
	}

	w.healed.tried = nil // the intervals have passed
	w.Heal(ctx, false, true, note)
	if got := strings.Join(sonarr.took(), ","); got != "FileList.io (Prowlarr)" {
		t.Errorf("with qBittorrent down, Sonarr tested %q (not the download client)", got)
	}
	if got := prowlarr.took(); len(got) > 0 {
		t.Errorf("Prowlarr tested %q again after a failed login", got)
	}
}

func TestHealClients(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cat, _ := catalog.Load()
	st, _ := sqlite.Open(ctx, filepath.Join(dir, "t.db"))
	defer st.Close()
	box, _ := secrets.Open(filepath.Join(dir, "secret.key"))
	stk := stack.NewManager(st, box, cat, stack.Paths{Dir: dir, AppData: dir}, noRunner{})
	off := false
	for _, id := range []string{"radarr", "prowlarr"} {
		stk.UpdateService(ctx, id, &off, nil)
	}
	cfg, _ := stk.Config(ctx)
	son := newFakeArr(cfg.Services["sonarr"].Values["api_key"])
	srv := httptest.NewServer(son)
	defer srv.Close()
	stk.UpdateService(ctx, "sonarr", nil, map[string]string{"port_8989": srv.URL[strings.LastIndex(srv.URL, ":")+1:]})
	w := New(stk, fakeDocker{})
	w.HostAddr = "127.0.0.1"
	var notes []string
	note := func(app, msg string, ok bool) { notes = append(notes, app+": "+msg) }

	w.Heal(ctx, true, false, note) // the apps were never connected: leave them
	w.Heal(ctx, false, true, note) // qBittorrent down: wait for it
	if dc := son.providers["downloadclient"]; len(dc) != 0 {
		t.Fatalf("added %v before the apps were connected, or with qBittorrent down", dc)
	}
	w.Heal(ctx, true, true, note)
	if dc := son.providers["downloadclient"]; len(dc) != 1 || dc[0].field("tvCategory") != "tv" {
		t.Errorf("download clients = %v", dc)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "added it back") {
		t.Errorf("notes = %q", notes)
	}
}
