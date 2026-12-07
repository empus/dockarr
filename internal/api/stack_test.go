package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/tasks"
)

type echoRunner struct{}

func (echoRunner) Run(_ context.Context, w io.Writer, args ...string) error {
	fmt.Fprintf(w, "compose %s\n", strings.Join(args, " "))
	return nil
}

func TestStackAPI(t *testing.T) {
	st := openStore(t)
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	box, _ := secrets.Open(filepath.Join(dir, "secret.key"))
	mgr := stack.NewManager(st, box, cat, stack.Paths{Dir: filepath.Join(dir, "stack"), AppData: filepath.Join(dir, "appdata"), HostAppData: "/opt/dockarr/appdata"}, echoRunner{})
	tc := newTestClient(t, New(Deps{Store: st, Stack: mgr, Tasks: tasks.New()}).Handler())

	tc.call("GET", "/api/stack", nil, 401)
	tc.signIn()

	gluetun := func() ServiceView {
		var out struct{ Services []ServiceView }
		json.Unmarshal(tc.call("GET", "/api/stack", nil, 200), &out)
		for _, s := range out.Services {
			if s.ID == "gluetun" {
				return s
			}
		}
		t.Fatal("gluetun missing")
		return ServiceView{}
	}
	wgKey := func() SettingView {
		for _, v := range gluetun().Settings {
			if v.Key == "wireguard_private_key" {
				return v
			}
		}
		t.Fatal("wireguard_private_key missing")
		return SettingView{}
	}
	if key := wgKey(); key.IsSet {
		t.Fatalf("key before = %+v", key)
	}
	tc.call("PUT", "/api/stack/services/gluetun", map[string]any{"values": map[string]string{"wireguard_private_key": "wg-secret"}}, 204)
	if key := wgKey(); !key.IsSet || key.Value != "" {
		t.Fatalf("secret leaked or not saved: %+v", key)
	}
	tc.call("PUT", "/api/stack/global", map[string]any{"values": map[string]string{"app_password": "app-secret", "plex_token": "plex-secret", "plex_host": "192.168.1.5"}}, 204)
	tc.call("PUT", "/api/stack/services/gluetun", map[string]any{"values": map[string]string{"port_9999": "1"}}, 422)
	tc.call("PUT", "/api/stack/global", map[string]any{"values": map[string]string{"data_dir": "not/absolute"}}, 422)

	var plan stack.Plan
	json.Unmarshal(tc.call("GET", "/api/stack/plan", nil, 200), &plan)
	if len(plan.Issues) != 0 || len(plan.Changes) != 13 || strings.Contains(plan.Diff, "wg-secret") || strings.Contains(plan.Diff, "plex-secret") {
		t.Fatalf("plan: %d issues, %d changes", len(plan.Issues), len(plan.Changes))
	}

	var task struct{ TaskID string }
	json.Unmarshal(tc.call("POST", "/api/stack/apply", map[string]any{"services": []string{"qbittorrent"}}, 202), &task)
	res, err := tc.c.Get(tc.url + "/api/stream/tasks/" + task.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(bufio.NewReader(res.Body))
	for _, want := range []string{"compose up --detach --pull missing gluetun qbittorrent", "event: end", `"state":"succeeded"`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("task stream missing %q:\n%s", want, body)
		}
	}
	tc.call("GET", "/api/tasks/"+task.TaskID, nil, 200)
	tc.call("GET", "/api/tasks/nope", nil, 404)
	tc.call("POST", "/api/stack/apply", map[string]any{"services": []string{"qbittorrent"}}, 422) // nothing pending now
	if res, _ := tc.c.Get(tc.url + "/api/stream/tasks/nope"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("stream of unknown task: %d", res.StatusCode)
	}
}
