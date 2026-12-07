package setup

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/registry"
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
