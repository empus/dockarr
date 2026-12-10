package setup

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/progress"
	"github.com/empus/dockarr/internal/registry"
	"github.com/empus/dockarr/internal/store"
)

// An update is found, sent once, applied after a backup, and rolled back to
// that backup and the catalog's tag.
func TestUpdateAndRollback(t *testing.T) {
	posts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/linuxserver/sonarr/tags/list":
			w.Write([]byte(`{"tags":["latest","4.0.20.3014-ls8","4.0.21.3020-ls9","5.0.0.1-develop"]}`))
		case "/hooks/1/tok":
			posts++
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	var runs []string
	s := newService(t, &fakeDocker{other: func(args []string) (string, error) {
		if args[0] == "run" {
			runs = append(runs, args[len(args)-1])
		}
		return "", nil
	}})
	s.registry = registry.Client{HTTP: srv.Client(), Base: map[string]string{"ghcr.io": srv.URL, "registry-1.docker.io": srv.URL}}
	s.notifier = notify.Client{HTTP: srv.Client(), DiscordAPI: srv.URL + "/hooks/"}
	ctx := context.Background()
	on := true
	s.stack.UpdateService(ctx, "sonarr", &on, nil)
	s.stack.UpdateGlobal(ctx, map[string]string{"discord_webhook": "https://discord.com/api/webhooks/1/tok", "app_password": "pw"})
	os.MkdirAll(filepath.Join(s.stack.Paths().AppData, "sonarr"), 0o755)

	u := s.CheckUpdates(ctx)
	if len(u.Updates) != 1 || u.Updates[0].Latest != "4.0.21.3020-ls9" || u.Updates[0].Current != "4.0.20.3014-ls8" || u.Updates[0].Major {
		t.Fatalf("updates = %+v", u)
	}
	s.CheckUpdates(ctx)
	if posts != 1 {
		t.Errorf("sent %d notifications for one new version, want 1", posts)
	}
	if ev, _ := s.store.Events(ctx, store.EventQuery{Kinds: []string{store.EventUpdate}}); len(ev) != 1 || ev[0].App != "Sonarr" {
		t.Errorf("update events = %+v, want one for Sonarr", ev)
	}
	if _, err := s.PrepareUpdate("sonarr", "5.0.0.1-develop"); err == nil {
		t.Error("accepted a tag the check didn't find")
	}

	run, err := s.PrepareUpdate("sonarr", "4.0.21.3020-ls9")
	if err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, io.Discard); err != nil {
		t.Fatal(err)
	}
	cfg, _ := s.stack.Config(ctx)
	u = s.Updates(ctx)
	if cfg.Services["sonarr"].Tag != "4.0.21.3020-ls9" || len(u.Updates) != 0 || len(u.Rollbacks) != 1 || u.Rollbacks[0].Backup == "" {
		t.Fatalf("after update: tag %q, %+v", cfg.Services["sonarr"].Tag, u)
	}
	if f, _ := s.stack.Desired(ctx); f.Services["sonarr"].Image != "lscr.io/linuxserver/sonarr:4.0.21.3020-ls9" {
		t.Errorf("image = %s", f.Services["sonarr"].Image)
	}

	runs = nil
	run, err = s.PrepareRollback("sonarr")
	if err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, io.Discard); err != nil {
		t.Fatal(err)
	}
	cfg, _ = s.stack.Config(ctx)
	if cfg.Services["sonarr"].Tag != "" || len(s.Updates(ctx).Rollbacks) != 0 {
		t.Errorf("after rollback: tag %q, %+v", cfg.Services["sonarr"].Tag, s.Updates(ctx))
	}
	if len(runs) != 2 || !strings.Contains(runs[0], "tar -czf") || !strings.Contains(runs[1], "tar -xzf /b/'"+u.Rollbacks[0].Backup+"'") {
		t.Errorf("rollback scripts = %q", runs)
	}
}

// Update all downloads every image before touching an app, then updates the
// VPN first, the apps on its network next and the rest by name.
func TestUpdateAll(t *testing.T) {
	var calls []string
	s := newService(t, &fakeDocker{other: func(args []string) (string, error) {
		switch args[0] {
		case "pull":
			calls = append(calls, "pull "+args[1])
		case "inspect":
			calls = append(calls, "inspect "+args[len(args)-1])
			return "running \n", nil
		}
		return "", nil
	}})
	ctx := context.Background()
	on := true
	for _, id := range []string{"sonarr", "radarr"} {
		s.stack.UpdateService(ctx, id, &on, nil)
	}
	s.stack.UpdateGlobal(ctx, map[string]string{"app_password": "pw"})
	if _, err := s.PrepareUpdateAll(); err == nil {
		t.Fatal("accepted with nothing to update")
	}
	s.upd.updates = []Update{{App: "sonarr", Current: "4.0.20.3014-ls8", Latest: "4.0.21.3020-ls9"}, {App: "radarr", Current: "5.1.0.1-ls1", Latest: "5.2.0.1-ls2"}}
	run, err := s.PrepareUpdateAll()
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := run(ctx, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	slices.Sort(calls[:2]) // pulled side by side
	want := []string{"pull lscr.io/linuxserver/radarr:5.2.0.1-ls2", "pull lscr.io/linuxserver/sonarr:4.0.21.3020-ls9", "inspect radarr", "inspect sonarr"}
	if !slices.Equal(calls, want) {
		t.Errorf("calls = %q\n%s", calls, out.String())
	}
	if cfg, _ := s.stack.Config(ctx); cfg.Services["sonarr"].Tag != "4.0.21.3020-ls9" || cfg.Services["radarr"].Tag != "5.2.0.1-ls2" {
		t.Errorf("tags: %q %q", cfg.Services["sonarr"].Tag, cfg.Services["radarr"].Tag)
	}

	list := []Update{{App: "sonarr"}, {App: "qbittorrent"}, {App: "gluetun"}, {App: "bazarr"}}
	s.updateOrder(list)
	var order []string
	for _, u := range list {
		order = append(order, u.App)
	}
	if !slices.Equal(order, []string{"gluetun", "qbittorrent", "bazarr", "sonarr"}) {
		t.Errorf("order = %q", order)
	}
}

// lockedWriter is safe to write from several goroutines, like a task's output.
type lockedWriter struct {
	mu sync.Mutex
	b  strings.Builder
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *lockedWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// A slow download says what's still downloading, so the task doesn't look stuck.
func TestPullProgress(t *testing.T) {
	defer func(d time.Duration) { progress.Every = d }(progress.Every)
	progress.Every = 20 * time.Millisecond
	s := newService(t, &fakeDocker{other: func(args []string) (string, error) {
		if args[0] == "pull" {
			time.Sleep(100 * time.Millisecond)
		}
		return "", nil
	}})
	var out lockedWriter
	list := []Update{{App: "sonarr", Latest: "4.0.21.3020-ls9"}, {App: "radarr", Latest: "5.2.0.1-ls2"}}
	if err := s.pullAll(context.Background(), &out, list); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"↓ Sonarr 4.0.21.3020-ls9", "… still downloading", "✓ Radarr 5.2.0.1-ls2", "of 2"} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}
