package setup

import (
	"errors"
	"strings"
	"testing"
)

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
	var mountScript, prepareScript, startupScript string
	mounted, ordered := false, true
	d := &fakeDocker{
		shell: func(script string) (string, error) {
			if strings.Contains(script, "/etc/fstab.dockarr-") {
				mountScript, mounted = script, true
				return "", nil
			}
			if strings.Contains(script, "grep -qF") && strings.Contains(script, dockerDropIn) {
				return map[bool]string{true: "yes\n", false: "no\n"}[ordered], nil
			}
			if strings.Contains(script, "isn't in /etc/fstab") {
				startupScript, ordered = script, true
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
	for _, want := range []string{"src='unas:/var/nfs/shared/data'", "opts='" + DefaultMountOptions + "'", "t='/data'", "nfs-common", "is not empty", `cp /etc/fstab "$backup"`, "systemd-escape --path --suffix=mount", "Wants=%s"} {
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

	// A share mounted before Docker waited for it at boot gets a fix.
	ordered = false
	run(t, s, "nas", "check", Input{})
	if f := checks(t, s, "nas")["fstab"]; f.Status != Warn || f.Fix != "startup" {
		t.Fatalf("fstab without Docker ordering = %+v", f)
	}
	if err := run(t, s, "nas", "startup", Input{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(startupScript, "d='/data'") || !strings.Contains(startupScript, "After=remote-fs.target %s") {
		t.Errorf("startup script = %s", startupScript)
	}
	run(t, s, "nas", "check", Input{})
	if f := checks(t, s, "nas")["fstab"]; f.Status != OK {
		t.Errorf("fstab after the fix = %+v", f)
	}
}

func TestFolderCase(t *testing.T) {
	var lay, acc Check
	folderChecks(&lay, &acc, parseFolders("dir\tmedia\trw\t1:1\tMedia\ndir\tmy shows\trw\t1:1\tMy Shows\n"), "1:1")
	if lay.Status != OK || !strings.Contains(lay.Detail, "Media/, My Shows/") || acc.Status != OK {
		t.Fatalf("layout = %+v access = %+v", lay, acc)
	}
}
