package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/tasks"
	"github.com/empus/dockarr/internal/wiring"
)

// noDocker fails every docker call, like a host without Docker.
type noDocker struct{}

func (noDocker) Run(context.Context, io.Writer, ...string) (string, error) {
	return "", errors.New("docker unavailable")
}

func TestSetupAPI(t *testing.T) {
	st := openStore(t)
	cat, _ := catalog.Load()
	dir := t.TempDir()
	box, _ := secrets.Open(filepath.Join(dir, "secret.key"))
	mgr := stack.NewManager(st, box, cat, stack.Paths{Dir: filepath.Join(dir, "stack"), AppData: filepath.Join(dir, "appdata")}, echoRunner{})
	wiz := setup.New(st, mgr, noDocker{}, host.DockerHost{Docker: noDocker{}}, wiring.New(mgr, noDocker{}))
	wiz.TraceURL = "http://127.0.0.1:1/unreachable"
	tc := newTestClient(t, New(Deps{Store: st, Stack: mgr, Setup: wiz, Tasks: tasks.New()}).Handler())

	tc.call("GET", "/api/setup", nil, 401)
	tc.signIn()

	var out struct {
		Steps    []setup.Step
		Complete bool
	}
	json.Unmarshal(tc.call("GET", "/api/setup", nil, 200), &out)
	if len(out.Steps) < 8 || out.Complete || out.Steps[0].ID != "services" {
		t.Fatalf("setup = %+v", out)
	}
	tc.call("PUT", "/api/setup/steps/host", map[string]bool{"done": true}, 422) // not checked yet
	tc.call("POST", "/api/setup/steps/host/explode", nil, 422)
	tc.call("POST", "/api/setup/steps/nas/mount", map[string]string{"server": "x;y", "export": "/d"}, 422)

	var task struct{ TaskID string }
	json.Unmarshal(tc.call("POST", "/api/setup/steps/host/check", nil, 202), &task)
	res, err := tc.c.Get(tc.url + "/api/stream/tasks/" + task.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(body), "[fail] Docker Engine") {
		t.Fatalf("check output:\n%s", body)
	}
	json.Unmarshal(tc.call("GET", "/api/setup", nil, 200), &out)
	if host := out.Steps[1]; host.ID != "host" || host.CheckedAt == nil || len(host.Checks) == 0 {
		t.Fatalf("host step after checks = %+v", host)
	}
	tc.call("PUT", "/api/setup/steps/host", map[string]bool{"done": true}, 422) // has failures
	tc.call("PUT", "/api/setup/steps/host", map[string]bool{"done": false}, 204)
}
