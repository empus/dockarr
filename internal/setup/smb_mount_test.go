package setup

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/stack"
)

const smbPassword = "p@ss, w0rd'$(id)"

func TestSMBFstabLine(t *testing.T) {
	src := smbSource(Input{Server: "unas", Share: "media"})
	cred := smbCredPath("/data")
	got := smbFstabLine(src, "/data", smbOptions(cred, "1000", "1001"))
	want := "//unas/media /data cifs credentials=/etc/dockarr/smb-data.cred,uid=1000,gid=1001,file_mode=0664,dir_mode=0775,vers=3,_netdev,nofail,noatime 0 0"
	if got != want {
		t.Fatalf("fstab line:\n got %s\nwant %s", got, want)
	}
	// Options and fstab fields are comma- and space-separated: the path
	// mustn't add either.
	if p := smbCredPath("/mnt/my media,x"); p != "/etc/dockarr/smb-mnt-my_media_x.cred" {
		t.Fatalf("cred path = %s", p)
	}
}

// The credentials file holds the login and only root can read it.
func TestSMBCredentials(t *testing.T) {
	if got := smbCredentials("bob", smbPassword); got != "username=bob\npassword="+smbPassword+"\n" {
		t.Fatalf("credentials = %q", got)
	}
	dir := filepath.Join(t.TempDir(), "dockarr")
	cred := filepath.Join(dir, "smb-data.cred")
	for range 2 { // the second run replaces the first file
		cmd := exec.Command("sh", "-c", "cred='"+cred+"'\n"+saveCred)
		cmd.Stdin = strings.NewReader(smbCredentials("bob", smbPassword))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	b, err := os.ReadFile(cred)
	if err != nil || string(b) != smbCredentials("bob", smbPassword) {
		t.Fatalf("file = %q, %v", b, err)
	}
	for p, mode := range map[string]os.FileMode{cred: 0o600, dir: 0o700} {
		if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != mode {
			t.Fatalf("%s: mode %v, want %v (%v)", p, fi.Mode().Perm(), mode, err)
		}
	}
	if _, err := os.Stat(cred + ".new"); !os.IsNotExist(err) {
		t.Fatalf("left %s.new behind", cred)
	}
}

func TestSMBValidation(t *testing.T) {
	var ie *InputError
	for _, bad := range []Input{
		{Protocol: "smb", Server: "unas; rm -rf /", Share: "media"},
		{Protocol: "smb", Server: "$(reboot)", Share: "media"},
		{Protocol: "smb", Server: "unas", Share: "media/../etc"},
		{Protocol: "smb", Server: "unas", Share: "media'"},
		{Protocol: "smb", Server: "unas", Share: "media,uid=0"},
		{Protocol: "smb", Server: "unas", Share: "my media"},
		{Protocol: "smb", Server: "unas", Share: "media\n/ / ext4"},
		{Protocol: "smb", Server: "unas", Share: ""},
		{Protocol: "ftp", Server: "unas", Share: "media"},
	} {
		if err := validateMount(&bad); !errors.As(err, &ie) {
			t.Errorf("accepted %+v", bad)
		}
	}
	ok := Input{Protocol: "smb", Server: "nas.lan", Share: "Media_2.0"}
	if err := validateMount(&ok); err != nil {
		t.Fatal(err)
	}

	login := func(user, pw string) error {
		_, _, err := smbLogin(&env{cfg: &stack.Config{Global: map[string]string{"smb_username": user, "smb_password": pw}}})
		return err
	}
	for _, user := range []string{"bob,uid=0", "bob\npassword=x", "bob smith", "bob'", "$(id)", "`id`", "../bob", "", "-o"} {
		if err := login(user, "secret"); !errors.As(err, &ie) {
			t.Errorf("accepted username %q", user)
		}
	}
	for _, pw := range []string{"", "a\nusername=root", "a\rb", "a\x00b", strings.Repeat("x", 257)} {
		if err := login("bob", pw); !errors.As(err, &ie) {
			t.Errorf("accepted password %q", pw)
		}
	}
	for _, user := range []string{"bob", "bob.smith@corp.lan", "media_rw-1"} {
		if err := login(user, smbPassword); err != nil {
			t.Errorf("rejected %q: %v", user, err)
		}
	}
}

// Mounting over SMB on Linux: the password goes in only on standard input,
// into the credentials file; fstab names that file. Then the checks know
// the share is SMB.
func TestSMBMountLinux(t *testing.T) {
	ctx := context.Background()
	var mountScript, share string
	mounted := false
	d := &fakeDocker{
		shell: func(script string) (string, error) {
			switch {
			case strings.Contains(script, "mount -t cifs"):
				mountScript, mounted = script, true
				return "", nil
			case strings.Contains(script, "grep -qF") && strings.Contains(script, dockerDropIn):
				return "yes\n", nil
			case mounted:
				return "mnt //unas/media cifs\ntab //unas/media\n", nil
			}
			return "mnt \ntab \n", nil
		},
		as: func(_ []string, script string) (string, error) {
			assertSafe(t, script)
			return share, nil
		},
	}
	s := newService(t, d)
	in := Input{Protocol: "smb", Server: "unas", Share: "media"}

	var ie *InputError
	if err := run(t, s, "nas", "mount", in); !errors.As(err, &ie) || mounted {
		t.Fatalf("mounted without a login: %v", err)
	}
	if err := s.stack.UpdateGlobal(ctx, map[string]string{"media_protocol": "smb", "smb_username": "bob", "smb_password": "pw, with spaces"}); err != nil {
		t.Fatal(err)
	}
	if err := run(t, s, "nas", "mount", in); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.stdin, []string{"username=bob\npassword=pw, with spaces\n"}) {
		t.Fatalf("stdin = %q", d.stdin)
	}
	for _, call := range d.calls {
		if strings.Contains(strings.Join(call, " "), "pw, with spaces") {
			t.Fatalf("password in a command line: %q", call)
		}
	}
	for _, want := range []string{"cifs-utils", saveCred, "/etc/fstab.dockarr-", "rm -f \"$cred\"",
		"'//unas/media /data cifs credentials=/etc/dockarr/smb-data.cred,uid=1000,gid=1000,", dockerDropIn} {
		if !strings.Contains(mountScript, want) {
			t.Errorf("mount script missing %q:\n%s", want, mountScript)
		}
	}
	if test, add := strings.Index(mountScript, "mount -t cifs"), strings.Index(mountScript, ">> /etc/fstab"); test < 0 || add < test {
		t.Error("fstab is changed before the test mount")
	}
	for _, bad := range []string{"sed -i", "umount -l", "chown", "chmod"} {
		if strings.Contains(mountScript, bad) {
			t.Errorf("mount script contains %q", bad)
		}
	}
	cfg, _ := s.stack.Config(ctx)
	if cfg.Global["nas_url"] != "unas" {
		t.Errorf("nas_url = %q", cfg.Global["nas_url"])
	}

	// Hardlinks failing over SMB: the check says why and suggests NFS.
	share = strings.Replace(existingShare, "link ok 2 4711 4711", "link ln: Operation not supported", 1)
	share = strings.Replace(share, "owner 977:988", "owner 1000:1000", 1)
	run(t, s, "nas", "check", Input{})
	c := checks(t, s, "nas")
	if c["mount"].Status != OK || c["fstab"].Status != OK {
		t.Fatalf("mount = %+v, fstab = %+v", c["mount"], c["fstab"])
	}
	if c["hardlink"].Status != Fail || !strings.Contains(c["hardlink"].Detail, "SMB") || !strings.Contains(c["hardlink"].Detail, "NFS") {
		t.Errorf("hardlink = %+v", c["hardlink"])
	}
	if c["owner"].Status != OK || !strings.Contains(c["owner"].Detail, "mounted with") {
		t.Errorf("owner = %+v", c["owner"])
	}

	// PUID changed after mounting: files still show as the mount's uid.
	// Run as that owner is offered, and why is explained.
	share = strings.Replace(existingShare, "owner 977:988", "owner 1000:1000", 1)
	if err := s.stack.UpdateGlobal(ctx, map[string]string{"puid": "1026", "pgid": "100"}); err != nil {
		t.Fatal(err)
	}
	run(t, s, "nas", "check", Input{})
	if o := checks(t, s, "nas")["owner"]; o.Status != Warn || o.Fix != "owner" || !strings.Contains(o.Detail, "mounted with uid and gid 1000:1000") {
		t.Errorf("owner after a PUID change = %+v", o)
	}
}

// Mounting over SMB on a Mac: the password reaches the System keychain
// through a temporary file, never a command line or the launch daemon, and
// the share is mounted as the Mac user.
func TestSMBMountMac(t *testing.T) {
	macUser = func() string { return "mike" }
	t.Cleanup(func() { macUser = defaultMacUser })
	const mnt = "/Volumes/media"
	mounts := "/dev/disk3s1s1 on / (apfs, sealed, local, read-only, journaled)\n"
	var admin, plist, stdin string
	s := newService(t, &fakeDocker{})
	s.machine = fakeMac{stdin: &stdin, shell: func(script string) (string, error) {
		switch {
		case script == "mount":
			return mounts, nil
		case strings.HasPrefix(script, "umask 077; f=$(mktemp"):
			return "/tmp/dockarr.pw\n", nil
		case strings.HasPrefix(script, "f=$(mktemp"):
			plist = script
			return "/tmp/dockarr.plist\n", nil
		case strings.HasPrefix(script, "osascript"):
			admin = script
			mounts += "//bob@unas/media on " + mnt + " (smbfs, nodev, nosuid, mounted by mike)\n"
		case strings.HasPrefix(script, "cat "+macDaemon):
			return macSMBPlist("bob", "unas", "media", mnt, "mike"), nil
		case strings.HasPrefix(script, "cd '"+mnt+"'"):
			return existingShare, nil
		}
		return "", nil
	}}
	ctx := context.Background()
	if err := s.stack.UpdateGlobal(ctx, map[string]string{"media_protocol": "smb", "smb_username": "bob", "smb_password": "p ss/€"}); err != nil {
		t.Fatal(err)
	}
	if err := run(t, s, "nas", "mount", Input{Protocol: "smb", Server: "unas", Share: "media"}); err != nil {
		t.Fatal(err)
	}
	if stdin != "p%20ss%2F%E2%82%AC" {
		t.Fatalf("stdin = %q", stdin)
	}
	for _, script := range []string{admin, plist} {
		if strings.Contains(script, "p ss") || strings.Contains(script, stdin) {
			t.Fatalf("password in a command line:\n%s", script)
		}
	}
	for _, want := range []string{"security add-generic-password -U -s " + macDaemonLabel, "/tmp/dockarr.pw", "PW=$PW su -m mike -c ", "chown mike", "launchctl bootstrap system"} {
		if !strings.Contains(admin, want) {
			t.Errorf("admin script missing %q:\n%s", want, admin)
		}
	}
	if cmd := macSMBMountCmd("bob", "unas", "media", mnt, "mike", 1); !strings.Contains(cmd, "su -m mike -c '/sbin/mount_smbfs -N //bob:$PW@unas/media /Volumes/media'") {
		t.Errorf("mount command: %s", cmd)
	}
	if strings.Contains(admin, "sudo") || strings.Contains(admin, "fstab") {
		t.Errorf("admin script uses sudo (which logs the command line) or fstab:\n%s", admin)
	}
	cfg, _ := s.stack.Config(ctx)
	if cfg.Global["data_dir"] != mnt {
		t.Fatalf("data_dir = %q", cfg.Global["data_dir"])
	}
	if c := checks(t, s, "nas"); c["mount"].Status != OK || c["fstab"].Status != OK {
		t.Fatalf("mount = %+v, fstab = %+v", c["mount"], c["fstab"])
	}
	if got := macSMBPlistFor("//bob@unas/media", mnt); got != macSMBPlist("bob", "unas", "media", mnt, "mike") {
		t.Fatalf("plist from the mount's source differs")
	}
	if macSMBPlistFor("garbage", mnt) != "" {
		t.Fatal("plist for an unparsable source")
	}
}
