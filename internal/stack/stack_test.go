package stack

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/store/sqlite"
)

var fixture = fstest.MapFS{
	"global.yaml": {Data: []byte(`
- {key: puid, label: PUID, type: int, default: "1000", required: true}
- {key: pgid, label: PGID, type: int, default: "1000", required: true}
- {key: tz, label: TZ, type: string, default: Etc/UTC, required: true}
- {key: data_dir, label: Data, type: path, default: /data, required: true}
- {key: scratch_dir, label: Scratch, type: path, default: /scratch, required: true}
`)},
	"manifests/vpn.yaml": {Data: []byte(`
id: vpn
name: VPN
category: vpn
image: example/vpn
tag: v1
default: true
healthcheck: true
cap_add: [NET_ADMIN]
volumes: [{source: appdata, target: /gluetun}]
files: [{path: auth/config.toml, content: "role = 1\n"}]
env:
  KEY: '{{ secret "key" }}'
  COUNTRIES: '{{ setting "countries" }}'
  TZ: '{{ global "tz" }}'
settings:
  - {key: key, label: Private key, type: secret, required: true}
  - {key: countries, label: Countries, type: string}
`)},
	"manifests/torrent.yaml": {Data: []byte(`
id: torrent
name: Torrent
category: download
image: example/torrent
tag: "2.0"
default: true
puid_env: true
network: vpn
ports: [{container: 8080, host: 8080, name: Web UI}]
env:
  PRICE: 'costs $5'
volumes:
  - {source: appdata, target: /config}
  - {source: data, target: /data}
  - {source: scratch, target: /scratch}
`)},
	"manifests/media.yaml": {Data: []byte(`
id: media
name: Media
category: media
image: example/media
tag: "3"
default: true
run_as_user: true
tmpfs: [/app/cache]
ports: [{container: 9000, host: 9000, name: Web UI}]
volumes:
  - {source: appdata, target: /config}
`)},
}

type fakeRunner struct {
	calls [][]string
	fail  string // fail when the first arg equals this
}

func (f *fakeRunner) Run(_ context.Context, _ io.Writer, args ...string) error {
	f.calls = append(f.calls, args)
	if args[0] == f.fail {
		return errors.New("compose failed")
	}
	return nil
}

func setup(t *testing.T) (*Manager, *fakeRunner, Paths) {
	t.Helper()
	cat, err := catalog.LoadFS(fixture)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	st, err := sqlite.Open(context.Background(), filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	box, err := secrets.Open(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	p := Paths{Dir: filepath.Join(dir, "stack"), AppData: filepath.Join(dir, "appdata"), HostAppData: "/opt/dockarr/appdata"}
	r := &fakeRunner{}
	return NewManager(st, box, cat, p, r), r, p
}

func apply(t *testing.T, m *Manager, ids ...string) error {
	t.Helper()
	run, err := m.PrepareApply(context.Background(), ids)
	if err != nil {
		return err
	}
	return run(context.Background(), io.Discard)
}

func plan(t *testing.T, m *Manager) Plan {
	t.Helper()
	p, err := m.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStackLifecycle(t *testing.T) {
	ctx := context.Background()
	m, runner, paths := setup(t)

	// A required secret is missing, so nothing can be applied yet.
	p := plan(t, m)
	if len(p.Issues) != 1 || p.Issues[0].Service != "vpn" || len(p.Changes) != 3 {
		t.Fatalf("initial plan = %+v", p)
	}
	var ie *IssuesError
	if err := apply(t, m); !errors.As(err, &ie) {
		t.Fatalf("apply with issues: err = %v", err)
	}
	// media has no issues and no missing dependencies, so it can go alone.
	if err := apply(t, m, "media"); err != nil {
		t.Fatalf("apply media: %v", err)
	}
	if got := runner.calls[0]; !slices.Equal(got, []string{"up", "--detach", "--pull", "missing", "media"}) {
		t.Fatalf("compose call = %q", got)
	}

	if err := m.UpdateService(ctx, "vpn", nil, map[string]string{"key": "s3cret", "countries": "Netherlands"}); err != nil {
		t.Fatal(err)
	}
	if err := apply(t, m); err != nil {
		t.Fatalf("apply all: %v", err)
	}
	if got := runner.calls[1]; !slices.Contains(got, "--remove-orphans") {
		t.Fatalf("full apply call = %q", got)
	}
	compose, _ := os.ReadFile(filepath.Join(paths.Dir, "compose.yaml"))
	secret, _ := os.ReadFile(filepath.Join(paths.Dir, "secrets", "vpn.env"))
	info, _ := os.Stat(filepath.Join(paths.Dir, "secrets", "vpn.env"))
	for _, want := range []string{
		"name: dockarr-stack",
		"network_mode: service:vpn",
		"condition: service_healthy",
		"- 8080:8080/tcp",  // published by the VPN container
		"PRICE: costs $$5", // escaped for compose
		"/opt/dockarr/appdata/torrent:/config",
		"user: 1000:1000",
		"- /app/cache", // tmpfs, writable whatever the user
		"- secrets/vpn.env",
		"max-size: 10m",
		"io.dockarr.config: ", // config file fingerprint
	} {
		if !strings.Contains(string(compose), want) {
			t.Errorf("compose.yaml missing %q", want)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(paths.AppData, "vpn", "auth", "config.toml")); string(b) != "role = 1\n" {
		t.Errorf("config file = %q", b)
	}
	if strings.Contains(string(compose), "s3cret") {
		t.Error("secret leaked into compose.yaml")
	}
	if !strings.Contains(string(secret), "KEY='s3cret'") || info.Mode().Perm() != 0o600 {
		t.Errorf("vpn.env = %q mode %v", secret, info.Mode().Perm())
	}
	if p := plan(t, m); len(p.Changes) != 0 || p.Diff != "" || len(p.Deployed) != 3 {
		t.Fatalf("plan after apply = %+v", p)
	}

	// Change one service; only it is pending and only it is applied.
	m.UpdateService(ctx, "media", nil, map[string]string{"port_9000": "9100"})
	m.UpdateService(ctx, "vpn", nil, map[string]string{"key": "rotated"})
	p = plan(t, m)
	if len(p.Changes) != 2 || p.Changes[0] != (Change{"media", "update", false}) || p.Changes[1] != (Change{"vpn", "update", true}) {
		t.Fatalf("plan after edits = %+v", p.Changes)
	}
	if !strings.Contains(p.Diff, "+      - 9100:9000/tcp") || strings.Contains(p.Diff, "rotated") {
		t.Fatalf("diff = %s", p.Diff)
	}
	if err := apply(t, m, "media"); err != nil {
		t.Fatal(err)
	}
	if p := plan(t, m); len(p.Changes) != 1 || p.Changes[0].Service != "vpn" {
		t.Fatalf("plan after partial apply = %+v", p.Changes)
	}

	// A failed compose run restores the previous files so the change stays pending.
	runner.fail = "up"
	if err := apply(t, m, "vpn"); err == nil {
		t.Fatal("expected failure")
	}
	if secret, _ := os.ReadFile(filepath.Join(paths.Dir, "secrets", "vpn.env")); !strings.Contains(string(secret), "s3cret") {
		t.Fatalf("secret not restored: %q", secret)
	}
	runner.fail = ""

	// Turning a service off removes it.
	off := false
	m.UpdateService(ctx, "media", &off, nil)
	if err := apply(t, m, "media"); err != nil {
		t.Fatal(err)
	}
	if last := runner.calls[len(runner.calls)-1]; !slices.Equal(last, []string{"rm", "--stop", "--force", "media"}) {
		t.Fatalf("removal call = %q", last)
	}
	if p := plan(t, m); slices.Contains(p.Deployed, "media") {
		t.Fatalf("media still deployed: %+v", p)
	}
}

func TestBusyAndValidation(t *testing.T) {
	ctx := context.Background()
	m, _, _ := setup(t)
	run, err := m.PrepareApply(ctx, []string{"media"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.PrepareApply(ctx, []string{"media"}); !errors.Is(err, ErrBusy) {
		t.Fatalf("second prepare err = %v, want ErrBusy", err)
	}
	run(ctx, io.Discard)

	var ve *ValidationError
	for _, err := range []error{
		m.UpdateService(ctx, "media", nil, map[string]string{"port_9000": "nope"}),
		m.UpdateService(ctx, "media", nil, map[string]string{"unknown": "x"}),
		m.UpdateService(ctx, "nope", nil, nil),
		m.UpdateGlobal(ctx, map[string]string{"data_dir": "relative/path"}),
		m.UpdateService(ctx, "vpn", nil, map[string]string{"key": "it's"}),
	} {
		if !errors.As(err, &ve) {
			t.Errorf("err = %v, want ValidationError", err)
		}
	}
	if _, err := m.PrepareUpdate("vpn"); !errors.As(err, &ve) {
		t.Fatalf("update of undeployed service: err = %v", err)
	}
}

func TestPreflightStopsDeploy(t *testing.T) {
	m, r, _ := setup(t)
	if err := m.UpdateService(context.Background(), "vpn", nil, map[string]string{"key": "s3cret"}); err != nil {
		t.Fatal(err)
	}
	var uses [][]string
	m.Preflight = func(_ context.Context, ids []string) error {
		uses = append(uses, ids)
		if slices.Contains(ids, "torrent") {
			return errors.New("the data folder is missing")
		}
		return nil
	}
	if err := apply(t, m, "torrent"); err == nil || len(r.calls) != 0 {
		t.Fatalf("apply with a missing folder: err = %v, compose calls = %v", err, r.calls)
	}
	if len(uses) != 1 || strings.Join(uses[0], ",") != "torrent,vpn" { // with the VPN it shares
		t.Fatalf("preflight ids = %v", uses)
	}
	if err := apply(t, m, "media"); err != nil || len(uses) != 2 {
		t.Fatalf("another app: err = %v, preflight calls = %d", err, len(uses))
	}
}

// A renamed container is rendered and applied under its new name, and the
// name docker commands use follows what's applied, not what's saved.
func TestContainerName(t *testing.T) {
	ctx := context.Background()
	m, _, _ := setup(t)
	if err := apply(t, m, "media"); err != nil {
		t.Fatal(err)
	}
	if got := m.Container("media"); got != "media" {
		t.Fatalf("container = %s, want its ID", got)
	}
	if err := m.UpdateService(ctx, "media", nil, map[string]string{catalog.ContainerNameKey: "bad name"}); err == nil {
		t.Error("accepted a name Docker refuses")
	}
	if err := m.UpdateService(ctx, "media", nil, map[string]string{catalog.ContainerNameKey: "dockarr-media"}); err != nil {
		t.Fatal(err)
	}
	if got := m.Container("media"); got != "media" {
		t.Errorf("before applying, container = %s; it's still the old one", got)
	}
	time.Sleep(10 * time.Millisecond) // a new modification time
	if err := apply(t, m, "media"); err != nil {
		t.Fatal(err)
	}
	if got := m.Container("media"); got != "dockarr-media" {
		t.Errorf("after applying, container = %s", got)
	}
	m.UpdateService(ctx, "vpn", nil, map[string]string{"key": "s3cret"})
	m.UpdateService(ctx, "torrent", nil, map[string]string{catalog.ContainerNameKey: "dockarr-media"})
	if _, err := m.PrepareApply(ctx, []string{"torrent"}); err == nil || !strings.Contains(err.Error(), "container name dockarr-media is also") {
		t.Errorf("two services with one name: %v", err)
	}
}

// qBittorrent's port for incoming peers is published, TCP and UDP and the
// same inside, only while it isn't routed through the VPN.
func TestListenPortWithoutVPN(t *testing.T) {
	ctx := context.Background()
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	st, _ := sqlite.Open(ctx, filepath.Join(dir, "t.db"))
	defer st.Close()
	box, _ := secrets.Open(filepath.Join(dir, "secret.key"))
	m := NewManager(st, box, cat, Paths{Dir: dir}, &fakeRunner{})
	published := func() string {
		f, err := m.Desired(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(append(f.Services["gluetun"].Ports, f.Services["qbittorrent"].Ports...), " ")
	}
	if got := published(); strings.Contains(got, "6881") {
		t.Errorf("on the VPN, published %s", got)
	}
	m.UpdateService(ctx, "qbittorrent", nil, map[string]string{"vpn": "false", "port_6881": "51413"})
	if got := published(); !strings.Contains(got, "51413:51413/tcp") || !strings.Contains(got, "51413:51413/udp") {
		t.Errorf("without the VPN, published %s", got)
	}
}
