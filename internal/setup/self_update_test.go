package setup

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/registry"
)

// A newer release is found from the image's tags (not pre-releases or
// other tags). Only an install from the release images, with its deploy
// folder known, updates itself: through a detached helper that pulls first,
// so a failed pull changes nothing.
func TestSelfUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/empus/dockarr/tags/list" {
			w.Write([]byte(`{"tags":["v0.1.0","v0.2.0","v0.3.0-rc1","main","sha-abc"]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	var runs [][]string
	s := newService(t, &fakeDocker{other: func(args []string) (string, error) {
		runs = append(runs, args)
		return "", nil
	}})
	// The apps' registries too, so the test never reaches the internet.
	s.registry = registry.Client{HTTP: srv.Client(), Base: map[string]string{"ghcr.io": srv.URL, "lscr.io": srv.URL, "registry-1.docker.io": srv.URL}}
	dir := t.TempDir()
	ctx := context.Background()

	s.Self = Self{Version: "v0.1.0-3-gabc1234", Image: SelfImage + ":v0.1.0"}
	if u := s.CheckUpdates(ctx); u.Dockarr != nil {
		t.Errorf("a build that isn't a release found %+v", u.Dockarr)
	}
	s.Self = Self{Version: "v0.1.0", Image: "dockarr:local", Log: filepath.Join(dir, "update.log"), HostLog: "/opt/dockarr/update.log"}
	u := s.CheckUpdates(ctx)
	if u.Dockarr == nil || u.Dockarr.Latest != "v0.2.0" || u.Dockarr.Auto || !strings.Contains(u.Dockarr.How, "built from source") {
		t.Fatalf("source build: %+v", u.Dockarr)
	}
	if _, err := s.PrepareSelfUpdate("v0.2.0"); err == nil {
		t.Error("a source build updated itself")
	}

	s.Self.Image, s.Self.DeployDir = SelfImage+":v0.1.0", "/home/me/dockarr/deploy"
	if u := s.CheckUpdates(ctx); u.Dockarr == nil || !u.Dockarr.Auto {
		t.Fatalf("image install: %+v", u.Dockarr)
	}
	if _, err := s.PrepareSelfUpdate("v0.9.9"); err == nil {
		t.Error("updated to a release the check didn't find")
	}
	run, err := s.PrepareSelfUpdate("v0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, io.Discard); err != nil {
		t.Fatal(err)
	}
	last := runs[len(runs)-1]
	script := last[len(last)-1]
	if !slices.Contains(last, "-d") || !slices.Contains(last, "io.dockarr.helper=self-update") {
		t.Errorf("helper isn't detached: %q", last)
	}
	if !strings.Contains(script, "docker pull 'ghcr.io/empus/dockarr:v0.2.0'") || !strings.Contains(script, "cd '/home/me/dockarr/deploy'") || !strings.Contains(script, "log='/opt/dockarr/update.log'") {
		t.Errorf("script:\n%s", script)
	}

	os.WriteFile(s.Self.Log, []byte("old\nThu: updating dockarr to x\nThu: done\n"), 0o644)
	if got := s.Updates(ctx).SelfLog; !slices.Equal(got, []string{"Thu: updating dockarr to x", "Thu: done"}) {
		t.Errorf("self log = %q", got)
	}
}

// The update script switches .env to the new image and keeps it once dockarr
// runs steadily on it; if it doesn't, it goes back to the old one.
func TestSelfUpdateScript(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	for _, c := range []struct {
		name, crashes, wantEnv, wantLog string
	}{
		{"works", "", "DOCKARR_IMAGE=ghcr.io/empus/dockarr:v0.2.0", "done"},
		{"crashes", "ghcr.io/empus/dockarr:v0.2.0", "DOCKARR_IMAGE=ghcr.io/empus/dockarr:v0.1.0", "back on ghcr.io/empus/dockarr:v0.1.0; the update failed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, bin := t.TempDir(), t.TempDir()
			os.WriteFile(filepath.Join(dir, ".env"), []byte("DOCKARR_HOME=/opt/dockarr\nDOCKARR_IMAGE=ghcr.io/empus/dockarr:v0.1.0\n"), 0o600)
			// docker: inspect says it keeps restarting while .env names the crashing image.
			fake := `#!/bin/sh
case "$1" in
inspect) if grep -qx "DOCKARR_IMAGE=` + c.crashes + `" .env; then echo "restarting 3"; else echo "running 0"; fi ;;
esac
exit 0
`
			os.WriteFile(filepath.Join(bin, "docker"), []byte(fake), 0o755)
			os.WriteFile(filepath.Join(bin, "sleep"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
			log := filepath.Join(dir, "update.log")
			script := selfUpdateScript(Self{DeployDir: dir, HostLog: log}, "ghcr.io/empus/dockarr:v0.2.0")
			cmd := exec.Command("sh", "-c", script)
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			env, _ := os.ReadFile(filepath.Join(dir, ".env"))
			got, _ := os.ReadFile(log)
			if !strings.Contains(string(env), c.wantEnv+"\n") || !strings.Contains(string(env), "DOCKARR_HOME=/opt/dockarr") || !strings.Contains(string(got), c.wantLog) {
				t.Errorf(".env:\n%s\nlog:\n%s", env, got)
			}
		})
	}
}
