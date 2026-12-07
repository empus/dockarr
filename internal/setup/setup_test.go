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

// A share that already has a library: torrents/, an existing Movies/ in its
// own case that the stack user can't write to, and no tv/ yet.
const existingShare = "dir\ttorrents\trw\t1000:1000\ttorrents\n" +
	"dir\ttorrents/tv\trw\t1000:1000\ttorrents/tv\n" +
	"dir\ttorrents/movies\trw\t1000:1000\ttorrents/Movies\n" +
	"dir\ttv\tmissing\n" +
	"dir\tmovies\tro\t1026:100\tMovies\n" + `dev 41 41
write ok 268435456 bytes (256.0MB) copied, 2.1 seconds, 121.9MB/s
owner 977:988
read ok
link ok 2 4711 4711
df unas:/x 9663676416 100 5368709120 40% /data
`

func TestNASMountAndChecks(t *testing.T) {
	var mountScript, prepareScript string
	mounted := false
	d := &fakeDocker{
		shell: func(script string) (string, error) {
			if strings.Contains(script, "/etc/fstab.dockarr-") {
				mountScript, mounted = script, true
				return "", nil
			}
			if mounted {
				return "mnt unas:/var/nfs/shared/data nfs4\ntab unas:/var/nfs/shared/data nfs\n", nil
			}
			return "mnt \ntab \n", nil
		},
		as: func(binds []string, script string) (string, error) {
			assertSafe(t, script)
			if strings.Contains(script, "created:") {
				prepareScript = script
				return "", nil
			}
			if strings.Contains(script, "mkdir") && !strings.Contains(script, `mkdir "$t"`) {
				t.Errorf("check script creates folders:\n%s", script)
			}
			return existingShare, nil
		},
	}
	s := newService(t, d)
	run(t, s, "nas", "check", Input{})
	if c := checks(t, s, "nas"); c["mount"].Status != Fail || c["mount"].Fix != "mount" || c["hardlink"].Status != Skip {
		t.Fatalf("unmounted checks: %+v", c)
	}
	for _, bad := range []Input{
		{Server: "unas; rm -rf /", Export: "/data"},
		{Server: "unas", Export: "data"},
		{Server: "unas", Export: "/a/../etc"},
		{Server: "unas", Export: "/data", Options: "rw;reboot"},
	} {
		var ie *InputError
		if _, err := s.Prepare("nas", "mount", bad); !errors.As(err, &ie) {
			t.Errorf("mount %+v: err = %v", bad, err)
		}
	}
	if err := run(t, s, "nas", "mount", Input{Server: "unas", Export: "/var/nfs/shared/data"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"src='unas:/var/nfs/shared/data'", "opts='" + DefaultMountOptions + "'", "t='/data'", "nfs-common", "is not empty", `cp /etc/fstab "$backup"`} {
		if !strings.Contains(mountScript, want) {
			t.Errorf("mount script missing %q", want)
		}
	}

	c := checks(t, s, "nas")
	for id, want := range map[string]string{"mount": OK, "fstab": OK, "layout": Fail, "access": Fail, "write": OK, "read": OK, "hardlink": OK, "owner": Warn, "space": OK} {
		if c[id].Status != want {
			t.Errorf("%s = %s (%s), want %s", id, c[id].Status, c[id].Detail, want)
		}
	}
	if d := c["layout"].Detail; !strings.Contains(d, "missing: tv/.") || c["layout"].Fix != "prepare" {
		t.Errorf("layout = %+v (only tv is missing; Movies/ counts as movies/)", c["layout"])
	}
	if d := c["access"].Detail; !strings.Contains(d, "Movies/ (owned by 1026:100)") || c["access"].Fix != "" {
		t.Errorf("access = %+v (must report the read-only folder without offering to change it)", c["access"])
	}

	if err := run(t, s, "nas", "prepare", Input{}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`if a=$(resolve "$p"); then echo "exists`, `mkdir "$new"`, "grep -ixF", "for p in 'torrents' 'torrents/tv' 'torrents/movies' 'tv' 'movies' 'recycle'; do"} {
		if !strings.Contains(prepareScript, want) {
			t.Errorf("prepare script missing %q", want)
		}
	}
}

func TestFolderCase(t *testing.T) {
	var lay, acc Check
	folderChecks(&lay, &acc, parseFolders("dir\tmedia\trw\t1:1\tMedia\ndir\tmy shows\trw\t1:1\tMy Shows\n"), "1:1")
	if lay.Status != OK || !strings.Contains(lay.Detail, "Media/, My Shows/") || acc.Status != OK {
		t.Fatalf("layout = %+v access = %+v", lay, acc)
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
	if !strings.Contains(c["ports"].Detail, "8989 (sonarr)") || strings.Contains(c["ports"].Detail, "8080") {
		t.Errorf("ports detail = %q", c["ports"].Detail)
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

// fakeMac is a Mac running dockarr natively.
type fakeMac struct{ shell func(string) (string, error) }

func (m fakeMac) Shell(_ context.Context, _ io.Writer, script string) (string, error) {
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
