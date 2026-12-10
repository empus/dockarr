package setup

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store/sqlite"
	"github.com/empus/dockarr/internal/wiring"
)

// fakeDocker answers docker CLI calls. Host scripts (privileged nsenter
// helpers), user-level tests (--user helpers) and execs are told apart so
// tests can script each.
type fakeDocker struct {
	mu    sync.Mutex
	calls [][]string
	stdin []string // what each RunInput call gave
	shell func(script string) (string, error)
	as    func(binds []string, script string) (string, error)
	other func(args []string) (string, error)
}

func (f *fakeDocker) Run(_ context.Context, _ io.Writer, args ...string) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, args)
	f.mu.Unlock()
	script := args[len(args)-1]
	switch {
	case args[0] == "run" && slices.Contains(args, "nsenter") && f.shell != nil:
		return f.shell(script)
	case args[0] == "run" && slices.Contains(args, "--user") && f.as != nil:
		var binds []string
		for i, a := range args {
			if a == "--volume" {
				binds = append(binds, args[i+1])
			}
		}
		return f.as(binds, script)
	case f.other != nil:
		return f.other(args)
	}
	return "", errors.New("unexpected docker call")
}

func (f *fakeDocker) RunInput(ctx context.Context, w io.Writer, stdin string, args ...string) (string, error) {
	f.mu.Lock()
	f.stdin = append(f.stdin, stdin)
	f.mu.Unlock()
	return f.Run(ctx, w, args...)
}

// nopRunner pretends every docker compose command works.
type nopRunner struct{}

func (nopRunner) Run(context.Context, io.Writer, ...string) error { return nil }

func newService(t *testing.T, d *fakeDocker) *Service {
	t.Helper()
	dir := t.TempDir()
	st, err := sqlite.Open(context.Background(), filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	box, _ := secrets.Open(filepath.Join(dir, "secret.key"))
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	mgr := stack.NewManager(st, box, cat, stack.Paths{Dir: filepath.Join(dir, "stack"), AppData: filepath.Join(dir, "appdata"), HostAppData: "/opt/dockarr/appdata", Backups: filepath.Join(dir, "backups"), HostBackups: "/opt/dockarr/backups"}, nopRunner{})
	s := New(st, mgr, d, host.DockerHost{Docker: d}, wiring.New(mgr, d))
	s.Wait = 0
	return s
}

func run(t *testing.T, s *Service, step, action string, in Input) error {
	t.Helper()
	fn, err := s.Prepare(step, action, in)
	if err != nil {
		return err
	}
	return fn(context.Background(), io.Discard)
}

func checks(t *testing.T, s *Service, step string) map[string]Check {
	t.Helper()
	steps, _, err := s.Steps(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]Check{}
	for _, st := range steps {
		if st.ID == step {
			for _, c := range st.Checks {
				out[c.ID] = c
			}
		}
	}
	return out
}

// assertSafe fails if a script that touches user folders could change or
// delete existing data.
func assertSafe(t *testing.T, script string) {
	t.Helper()
	for _, bad := range []string{"chown", "chmod", "mkdir -p", "rm -r", "rm -f /", "mv "} {
		if strings.Contains(script, bad) {
			t.Errorf("script on user data contains %q:\n%s", bad, script)
		}
	}
}

func TestScratchStepAndProgress(t *testing.T) {
	ctx := context.Background()
	created := false
	d := &fakeDocker{
		shell: func(script string) (string, error) {
			if strings.Contains(script, `mkdir "$d/incomplete"`) {
				if !strings.Contains(script, `if [ -e "$d/incomplete" ]`) {
					t.Error("prepare doesn't check for an existing incomplete/ first")
				}
				created = true
				return "", nil
			}
			return "dir yes\nsrc /dev/sdb1 /dev/sda1\ndf /dev/sdb1 157286400 1024 157285376 1% /scratch\n", nil
		},
		as: func(binds []string, script string) (string, error) {
			assertSafe(t, script)
			if !slices.Equal(binds, []string{"/scratch:/scratch"}) {
				t.Errorf("binds = %q", binds)
			}
			if !strings.Contains(script, "mkdir incomplete/.dockarr-check-") {
				t.Errorf("write test isn't in a fresh folder:\n%s", script)
			}
			if !created {
				return "missing\n", nil
			}
			return "268435456 bytes (256.0MB) copied, 0.5 seconds, 512.0MB/s\n", nil
		},
	}
	s := newService(t, d)

	if err := s.SetDone(ctx, "scratch", true); err == nil {
		t.Fatal("marked done before any checks ran")
	}
	run(t, s, "scratch", "check", Input{})
	c := checks(t, s, "scratch")
	if c["path"].Status != OK || c["size"].Status != OK || c["write"].Status != Fail || c["write"].Fix != "prepare" {
		t.Fatalf("checks before prepare: %+v", c)
	}
	if err := s.SetDone(ctx, "scratch", true); err == nil {
		t.Fatal("marked done with a failing check")
	}
	if err := run(t, s, "scratch", "prepare", Input{}); err != nil {
		t.Fatal(err)
	}
	if c := checks(t, s, "scratch"); c["write"].Status != OK || !strings.Contains(c["write"].Detail, "512.0MB/s") {
		t.Fatalf("write after prepare: %+v", c["write"])
	}
	if err := s.SetDone(ctx, "scratch", true); err != nil {
		t.Fatal(err)
	}
	steps, complete, _ := s.Steps(ctx)
	i := slices.IndexFunc(steps, func(st Step) bool { return st.ID == "scratch" })
	if !steps[i].Done || complete {
		t.Fatalf("progress: %+v complete=%v", steps[i], complete)
	}
}

func TestScratchExistingFolderNotWritable(t *testing.T) {
	d := &fakeDocker{
		shell: func(string) (string, error) { return "dir yes\nsrc /dev/sdb1 /dev/sda1\ndf x 1 1 1 1% /\n", nil },
		as: func(_ []string, _ string) (string, error) {
			return "", errors.New("mkdir: can't create directory: Permission denied")
		},
	}
	s := newService(t, d)
	run(t, s, "scratch", "check", Input{})
	if c := checks(t, s, "scratch")["write"]; c.Status != Fail || c.Fix != "" || !strings.Contains(c.Detail, "never changes existing folders") {
		t.Fatalf("write = %+v (an existing folder must not be offered a fix that changes it)", c)
	}
}

func TestHostChecks(t *testing.T) {
	ipSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "fl=1\nip=203.0.113.9\nts=%.3f\n", float64(time.Now().UnixMilli())/1000)
	}))
	defer ipSrv.Close()
	d := &fakeDocker{
		shell: func(string) (string, error) {
			// Something on the host already listens on 8989 (sonarr's port) and 22.
			return "/dev/sda1 50000000 20000000 30000000 40% /\n---\n" +
				"  sl  local_address rem_address   st\n" +
				"   0: 00000000:231D 00000000:0000 0A 0\n" +
				"   1: 00000000:0016 00000000:0000 0A 0\n" +
				"   2: 0100007F:1F90 0100007F:9999 01 0\n", nil
		},
		other: func(args []string) (string, error) {
			switch args[0] {
			case "version":
				return "29.1.0\n", nil
			case "compose":
				return "5.8.1\n", nil
			case "info":
				return "4|8253050880|/var/lib/docker|Ubuntu 24.04\n", nil
			case "ps":
				return "", nil
			}
			return "", errors.New("unexpected")
		},
	}
	s := newService(t, d)
	s.TraceURL = ipSrv.URL
	run(t, s, "host", "check", Input{})
	c := checks(t, s, "host")
	for id, want := range map[string]string{"docker": OK, "compose": OK, "cpu": OK, "memory": OK, "disk": OK, "ports": Fail, "clock": OK} {
		if c[id].Status != want {
			t.Errorf("%s = %s (%s), want %s", id, c[id].Status, c[id].Detail, want)
		}
	}
	if !strings.Contains(c["ports"].Detail, "8989 (Sonarr; 8990 is free)") || strings.Contains(c["ports"].Detail, "8080") || c["ports"].Fix != "freeports" {
		t.Errorf("ports = %+v", c["ports"])
	}
	if err := run(t, s, "host", "freeports", Input{}); err != nil {
		t.Fatal(err)
	}
	cfg, _ := s.stack.Config(context.Background())
	if got := cfg.Services["sonarr"].Values["port_8989"]; got != "8990" {
		t.Errorf("Sonarr's port after Use free ports = %s", got)
	}
	if c := checks(t, s, "host")["ports"]; c.Status != OK {
		t.Errorf("ports after moving: %+v", c)
	}
	if err := s.clashError(context.Background(), []string{"sonarr"}); err != nil {
		t.Errorf("preflight after moving: %v", err)
	}
	s.stack.UpdateService(context.Background(), "sonarr", nil, map[string]string{"port_8989": "8989"})
	if err := s.clashError(context.Background(), []string{"sonarr"}); err == nil || !strings.Contains(err.Error(), "8989 (Sonarr; 8990 is free)") {
		t.Errorf("preflight with the port in use: %v", err)
	}
}

func TestBusy(t *testing.T) {
	s := newService(t, &fakeDocker{})
	if _, err := s.Prepare("host", "check", Input{}); err != nil {
		t.Fatal(err)
	}
	s.SetTaskID("t1")
	if r := s.Running(); r == nil || r.Step != "host" || r.Action != "check" || r.TaskID != "t1" {
		t.Fatalf("running = %+v", r)
	}
	if _, err := s.Prepare("nas", "check", Input{}); !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "host: check") {
		t.Fatalf("err = %v, want ErrBusy naming host: check", err)
	}
	var ie *InputError
	if _, err := s.Prepare("vpn", "explode", Input{}); !errors.As(err, &ie) {
		t.Fatalf("unknown action: %v", err)
	}
}

func TestSetINI(t *testing.T) {
	in := "[BitTorrent]\nSession\\Port=6881\n\n[WebUI]\nAddress=*\n"
	out := setINI(in, "BitTorrent", `Session\Port`, "51413")
	out = setINI(out, "BitTorrent", `Session\TempPathEnabled`, "true")
	out = setINI(out, "WebUI", "LocalHostAuth", "false")
	out = setINI(out, "Meta", "MigrationVersion", "12")
	want := "[BitTorrent]\nSession\\Port=51413\nSession\\TempPathEnabled=true\n\n[WebUI]\nAddress=*\nLocalHostAuth=false\n\n[Meta]\nMigrationVersion=12\n"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestQbitPassword(t *testing.T) {
	m := regexp.MustCompile(`^"@ByteArray\(([^:]+):([^)]+)\)"$`).FindStringSubmatch(qbitPassword("hunter22"))
	if m == nil {
		t.Fatal("bad format")
	}
	salt, _ := base64.StdEncoding.DecodeString(m[1])
	key, _ := pbkdf2.Key(sha512.New, "hunter22", salt, 100000, 64)
	if len(salt) != 16 || base64.StdEncoding.EncodeToString(key) != m[2] {
		t.Fatal("hash doesn't verify")
	}
}

func TestQbitLoginMatches(t *testing.T) {
	s := newService(t, &fakeDocker{})
	e := &env{cfg: &stack.Config{Global: map[string]string{"app_username": "admin", "app_password": "hunter22"}}}
	os.MkdirAll(filepath.Dir(s.qbitConf()), 0o755)
	conf := setINI(setINI("", "WebUI", "Username", "admin"), "WebUI", `Password_PBKDF2`, qbitPassword("hunter22"))
	os.WriteFile(s.qbitConf(), []byte(conf), 0o600)
	if !s.qbitLoginMatches(e) {
		t.Error("the app login should match")
	}
	e.cfg.Global["app_password"] = "changed"
	if s.qbitLoginMatches(e) {
		t.Error("a changed password must not match")
	}
}

func TestConfiguredFolders(t *testing.T) {
	s := newService(t, &fakeDocker{})
	ctx := context.Background()
	if err := s.stack.UpdateGlobal(ctx, map[string]string{"tv_dir": "media/TV Shows", "movies_dir": "media/movies", "tv_category": "series"}); err != nil {
		t.Fatal(err)
	}
	e, err := s.env(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := quoted(layout(e)); got != "'torrents' 'torrents/series' 'torrents/movies' 'media/TV Shows' 'media/movies' 'recycle'" {
		t.Fatalf("layout = %s", got)
	}
	if err := s.stack.UpdateGlobal(ctx, map[string]string{"tv_dir": "../etc"}); err == nil {
		t.Fatal("a folder outside the share was accepted")
	}
}

// fakeMac is a Mac running dockarr natively. stdin, if set, gets what
// ShellInput is given.
type fakeMac struct {
	shell func(string) (string, error)
	stdin *string
}

func (m fakeMac) Shell(_ context.Context, _ io.Writer, script string) (string, error) {
	return m.shell(script)
}
func (m fakeMac) ShellInput(_ context.Context, _ io.Writer, stdin, script string) (string, error) {
	if m.stdin != nil {
		*m.stdin = stdin
	}
	return m.shell(script)
}
func (fakeMac) OS() string { return "darwin" }

func TestMacNAS(t *testing.T) {
	const src, mnt = "unas:/var/nfs/shared/media", "/Volumes/media"
	mounts := "/dev/disk3s1s1 on / (apfs, sealed, local, read-only, journaled)\n"
	daemon := ""
	var admin string
	s := newService(t, &fakeDocker{})
	s.machine = fakeMac{shell: func(script string) (string, error) {
		switch {
		case script == "mount":
			return mounts, nil
		case strings.HasPrefix(script, "f=$(mktemp"):
			return "/tmp/dockarr.x\n", nil
		case strings.HasPrefix(script, "osascript"):
			admin = script
			mounts += src + " on " + mnt + " (nfs, nodev, nosuid, mounted by root)\n"
			daemon = macDaemonPlist(src, mnt)
		case strings.HasPrefix(script, "cat "+macDaemon):
			return daemon, nil
		case strings.HasPrefix(script, "cd '"+mnt+"'"): // share tests run on the Mac itself
			assertSafe(t, script)
			return existingShare, nil
		}
		return "", nil
	}}
	ctx := context.Background()

	if err := run(t, s, "nas", "mount", Input{Server: "unas", Export: "/var/nfs/shared/media"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"with administrator privileges", "mount -t nfs -o resvport,nfc ", src, "launchctl bootstrap system " + macDaemon} {
		if !strings.Contains(admin, want) {
			t.Errorf("admin script missing %q:\n%s", want, admin)
		}
	}
	if strings.Contains(admin, "fstab") {
		t.Errorf("touched fstab on macOS: %s", admin)
	}
	cfg, err := s.stack.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Global["data_dir"]; got != mnt {
		t.Fatalf("data_dir = %q", got)
	}
	c := checks(t, s, "nas")
	if c["mount"].Status != OK || c["fstab"].Status != OK || c["write"].Status != OK || c["owner"].Status != OK {
		t.Fatalf("checks: %+v", c)
	}

	// Mounted some other way: offer to add the startup mount.
	daemon = ""
	run(t, s, "nas", "check", Input{})
	if f := checks(t, s, "nas")["fstab"]; f.Status != Warn || f.Fix != "startup" {
		t.Fatalf("fstab without daemon = %+v", f)
	}
	admin = ""
	if err := run(t, s, "nas", "startup", Input{}); err != nil || !strings.Contains(admin, macDaemon) {
		t.Fatalf("startup: %v\n%s", err, admin)
	}
}

func TestMacParsing(t *testing.T) {
	ports := lsofListening("COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
		"com.docke 1 mike 1u IPv6 0x1 0t0 TCP *:8989 (LISTEN)\n" +
		"ControlCe 2 mike 2u IPv4 0x2 0t0 TCP 127.0.0.1:7000 (LISTEN)\n")
	if !ports[8989] || !ports[7000] || len(ports) != 2 {
		t.Fatalf("ports = %v", ports)
	}
	if src, fs, ok := macMount("//guest@unas/media on /Volumes/media (smbfs, nodev)\n", "/Volumes/media"); !ok || src != "//guest@unas/media" || fs != "smbfs" {
		t.Fatalf("macMount = %q %q %v", src, fs, ok)
	}
}

// With SABnzbd on, the scratch step also needs usenet/: the check says it's
// missing, and Prepare folder creates only that, leaving incomplete/ alone.
func TestScratchUsenetFolder(t *testing.T) {
	ctx := context.Background()
	var made []string
	d := &fakeDocker{
		shell: func(script string) (string, error) {
			if strings.Contains(script, "mkdir \"$d/") {
				if strings.Contains(script, `mkdir "$d/usenet"`) {
					made = append(made, "usenet")
					return "created\n", nil
				}
				return "", nil // incomplete/ exists: left as is
			}
			return "dir yes\nsrc /dev/sdb1 /dev/sda1\ndf /dev/sdb1 157286400 1024 157285376 1% /scratch\n", nil
		},
		as: func(_ []string, script string) (string, error) {
			assertSafe(t, script)
			if strings.Contains(script, "[ ! -d usenet ]") && len(made) == 0 {
				return "missing\n", nil
			}
			return "268435456 bytes (256.0MB) copied, 0.5 seconds, 512.0MB/s\n", nil
		},
	}
	s := newService(t, d)
	on := true
	if err := s.stack.UpdateService(ctx, "sabnzbd", &on, nil); err != nil {
		t.Fatal(err)
	}
	run(t, s, "scratch", "check", Input{})
	if c := checks(t, s, "scratch")["write"]; c.Status != Fail || c.Fix != "prepare" || !strings.Contains(c.Detail, "usenet/ doesn't exist") {
		t.Fatalf("before: %+v", c)
	}
	if err := run(t, s, "scratch", "prepare", Input{}); err != nil {
		t.Fatal(err)
	}
	if c := checks(t, s, "scratch")["write"]; c.Status != OK || c.Detail != "incomplete/ and usenet/ are writable, writes at 512.0MB/s" {
		t.Fatalf("after: %+v", c)
	}
	if !slices.Equal(made, []string{"usenet"}) || !s.scratchMade(ctx, "/scratch", "usenet") || s.scratchMade(ctx, "/scratch", "incomplete") {
		t.Fatalf("made %q", made)
	}
}

// A container outside the stack with a stack app's name is reported, never
// touched, and Rename ours gives the stack's a free name.
func TestNameClashes(t *testing.T) {
	ctx := context.Background()
	ps := "sonarr\tmedia\tlinuxserver/sonarr\texited\ndockarr-sonarr\t\tbusybox\trunning\nradarr\tdockarr-stack\tlscr.io/linuxserver/radarr\trunning\n"
	d := &fakeDocker{other: func(args []string) (string, error) {
		if args[0] == "ps" && args[1] == "--all" {
			return ps, nil
		}
		return "", nil
	}}
	s := newService(t, d)
	c := s.namesCheck(ctx, nil)
	if c.Status != Fail || c.Fix != "rename" || !strings.Contains(c.Detail, "Sonarr's name is taken by sonarr (from compose project media, image linuxserver/sonarr, exited); dockarr-sonarr-2 is free") || strings.Contains(c.Detail, "Radarr") {
		t.Fatalf("names = %+v", c)
	}
	if err := s.clashError(ctx, []string{"sonarr"}); err == nil || !strings.Contains(err.Error(), "Rename ours") {
		t.Errorf("preflight: %v", err)
	}
	if err := s.renameContainers(ctx, io.Discard, nil, Input{}); err != nil {
		t.Fatal(err)
	}
	cfg, _ := s.stack.Config(ctx)
	if got := cfg.Services["sonarr"].Values["container_name"]; got != "dockarr-sonarr-2" {
		t.Errorf("renamed to %q", got)
	}
	if c := s.namesCheck(ctx, nil); c.Status != OK {
		t.Errorf("after renaming: %+v", c)
	}
	e, _ := s.env(ctx)
	if h := s.plexHere(ctx, e); h != nil {
		t.Errorf("found Plex in %+v", h)
	}
	ps = "my-plex\tmedia\tplexinc/pms-docker:latest\texited\n"
	if h := s.plexHere(ctx, e); h == nil || h.Name != "my-plex" || h.Clash || h.Project != "media" {
		t.Errorf("Plex here = %+v", h)
	}
}

// The stack's own Plex, on the host's network, listening on 32400 isn't a
// clash; something else there while it isn't running is.
func TestPortClashHostNetwork(t *testing.T) {
	ctx := context.Background()
	ps := "plex\t\n"
	s := newService(t, &fakeDocker{
		shell: func(string) (string, error) {
			return "  sl  local_address rem_address   st\n   0: 00000000:7E90 00000000:0000 0A 0\n", nil
		},
		other: func(args []string) (string, error) {
			if args[0] == "ps" && args[1] == "--filter" {
				return ps, nil
			}
			return "", nil
		},
	})
	on := true
	s.stack.UpdateService(ctx, "plex", &on, nil)
	if cs, err := s.portClashes(ctx, nil, nil); err != nil || len(cs) != 0 {
		t.Errorf("with the stack's Plex running: %+v %v", cs, err)
	}
	ps = ""
	if cs, _ := s.portClashes(ctx, nil, nil); len(cs) != 1 || cs[0].Port != 32400 || cs[0].Free != 0 {
		t.Errorf("with something else on 32400: %+v", cs)
	}
}
