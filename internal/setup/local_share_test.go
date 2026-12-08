package setup

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// localHost fakes a Linux host whose media folder is /srv/media.
type localHost struct {
	exists     bool
	mnt        string // "<source> <target> <fstype>", as findmnt prints it
	tab        string // "<source> <options>" from /etc/fstab
	ordered    bool   // Docker waits for the mount
	createdBy  string
	startupBy  string
	mountedNAS bool
}

func (h *localHost) docker(t *testing.T) *fakeDocker {
	return &fakeDocker{
		shell: func(script string) (string, error) {
			switch {
			case strings.Contains(script, "findmnt -n -r -o SOURCE,TARGET,FSTYPE"):
				var out strings.Builder
				if h.exists {
					out.WriteString("dir yes\n")
				}
				f := strings.Fields(h.mnt)
				out.WriteString("mnt " + f[0] + " " + f[1] + "\nfs " + f[2] + "\n")
				out.WriteString("tab " + h.tab + "\n")
				return out.String(), nil
			case strings.Contains(script, `mkdir "$d"`):
				h.createdBy, h.exists = script, true
				return "", nil
			case strings.Contains(script, "&& echo yes || echo no") && strings.Contains(script, "/srv/media"):
				return map[bool]string{true: "yes", false: "no"}[h.exists], nil
			case strings.Contains(script, "grep -qF") && strings.Contains(script, dockerDropIn):
				return map[bool]string{true: "yes", false: "no"}[h.ordered], nil
			case strings.Contains(script, "isn't in /etc/fstab"):
				h.startupBy, h.ordered = script, true
				return "", nil
			case strings.Contains(script, "/proc/self/mounts"): // NAS mode: what's mounted at the data folder
				if h.mountedNAS {
					return "mnt unas:/media nfs4\ntab unas:/media\n", nil
				}
				return "mnt \ntab \n", nil
			}
			return "", nil
		},
		as: func(_ []string, script string) (string, error) {
			assertSafe(t, script)
			if strings.Contains(script, "created:") {
				return "", nil
			}
			return existingShare, nil
		},
	}
}

func localService(t *testing.T, h *localHost) *Service {
	t.Helper()
	s := newService(t, h.docker(t))
	if err := s.stack.UpdateGlobal(context.Background(), map[string]string{"media_storage": "local", "data_dir": "/srv/media"}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLocalMediaFolder(t *testing.T) {
	h := &localHost{mnt: "/dev/sda1 / ext4"}
	s := localService(t, h)

	// A missing folder: offered to create, and nothing to mount.
	run(t, s, "nas", "check", Input{})
	c := checks(t, s, "nas")
	if c["mount"].Status != Fail || c["mount"].Fix != "prepare" || c["write"].Status != Skip {
		t.Fatalf("missing folder: mount = %+v, write = %+v", c["mount"], c["write"])
	}
	var ie *InputError
	if err := run(t, s, "nas", "mount", Input{Server: "unas", Export: "/media"}); !errors.As(err, &ie) {
		t.Fatalf("mount with local media: err = %v", err)
	}
	if err := s.Preflight(context.Background(), []string{"data_dir"}); err == nil {
		t.Fatal("preflight passed with the data folder missing")
	}

	// Create folders makes only the folder itself, for the stack user.
	if err := run(t, s, "nas", "prepare", Input{}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"d='/srv/media'", `[ -d "$d" ] && exit 0`, `mkdir "$d"`, "chown '1000:1000' \"$d\""} {
		if !strings.Contains(h.createdBy, want) {
			t.Errorf("create script missing %q:\n%s", want, h.createdBy)
		}
	}
	if strings.Contains(h.createdBy, "mkdir -p") {
		t.Errorf("create script makes parent folders:\n%s", h.createdBy)
	}
	if err := s.Preflight(context.Background(), []string{"data_dir"}); err != nil {
		t.Fatalf("preflight with the folder there: %v", err)
	}

	// On the system disk: a warning, and nothing to wait for at boot.
	run(t, s, "nas", "check", Input{})
	c = checks(t, s, "nas")
	if c["mount"].Status != Warn || !strings.Contains(c["mount"].Detail, "system disk") || c["fstab"].Status != OK {
		t.Fatalf("system disk: mount = %+v, fstab = %+v", c["mount"], c["fstab"])
	}
	if c["write"].Status != OK || c["hardlink"].Status != OK || c["nasapi"].Status != Skip {
		t.Errorf("system disk: write = %+v, hardlink = %+v, nasapi = %+v", c["write"], c["hardlink"], c["nasapi"])
	}

	// Its own disk, in fstab with nofail: Docker must wait for it.
	h.mnt, h.tab = "/dev/sdb1 /srv ext4", "UUID=1 defaults,nofail"
	run(t, s, "nas", "check", Input{})
	c = checks(t, s, "nas")
	if c["mount"].Status != OK || c["fstab"].Status != Warn || c["fstab"].Fix != "startup" {
		t.Fatalf("own disk: mount = %+v, fstab = %+v", c["mount"], c["fstab"])
	}
	if err := run(t, s, "nas", "startup", Input{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.startupBy, "findmnt -n -r -o TARGET --target \"$d\"") {
		t.Errorf("startup script doesn't find the disk's mount point:\n%s", h.startupBy)
	}
	run(t, s, "nas", "check", Input{})
	if f := checks(t, s, "nas")["fstab"]; f.Status != OK {
		t.Errorf("own disk after the fix: fstab = %+v", f)
	}

	// Without nofail, boot itself waits for the disk.
	h.tab, h.ordered = "UUID=1 defaults", false
	run(t, s, "nas", "check", Input{})
	if f := checks(t, s, "nas")["fstab"]; f.Status != OK || f.Fix != "" {
		t.Errorf("own disk without nofail: fstab = %+v", f)
	}
}

func TestPreflightNASNotMounted(t *testing.T) {
	h := &localHost{}
	s := newService(t, h.docker(t))
	if err := s.Preflight(context.Background(), []string{"data_dir"}); err == nil || !strings.Contains(err.Error(), "nothing is mounted") {
		t.Fatalf("preflight without the share: %v", err)
	}
	h.mountedNAS = true
	if err := s.Preflight(context.Background(), []string{"data_dir"}); err != nil {
		t.Fatalf("preflight with the share mounted: %v", err)
	}
}

// TestMacLocalMedia feeds the checks what the macOS script printed on a real
// Mac: the internal disk (behind its /System/Volumes/Data firmlink) and an
// external disk whose name has a space.
func TestMacLocalMedia(t *testing.T) {
	const dir = "/Volumes/My Disk/media"
	disk, created := "", ""
	s := newService(t, &fakeDocker{})
	s.machine = fakeMac{shell: func(script string) (string, error) {
		switch {
		case strings.Contains(script, `df -P "$d"`):
			if disk == "" {
				return "mnt \nfs \n", nil
			}
			return "dir yes\n" + disk, nil
		case strings.Contains(script, `mkdir "$d"`):
			created, disk = script, "mnt /dev/disk3s5 /System/Volumes/Data\nfs apfs\n"
			return "", nil
		case strings.Contains(script, "&& echo yes || echo no"):
			return map[bool]string{true: "yes", false: "no"}[disk != ""], nil
		case strings.HasPrefix(script, "cd '"+dir+"'"):
			assertSafe(t, script)
			return existingShare, nil
		}
		return "", nil
	}}
	ctx := context.Background()
	if err := s.stack.UpdateGlobal(ctx, map[string]string{"media_storage": "local", "data_dir": dir}); err != nil {
		t.Fatal(err)
	}

	run(t, s, "nas", "check", Input{})
	if c := checks(t, s, "nas")["mount"]; c.Status != Fail || c.Fix != "prepare" {
		t.Fatalf("missing folder: %+v", c)
	}
	if err := run(t, s, "nas", "prepare", Input{}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(created, "chown") {
		t.Errorf("chowned on a Mac, where Docker Desktop maps ownership:\n%s", created)
	}

	run(t, s, "nas", "check", Input{})
	c := checks(t, s, "nas")
	if c["mount"].Status != OK || !strings.Contains(c["mount"].Detail, "Mac's own disk") || c["fstab"].Status != OK {
		t.Fatalf("internal disk: mount = %+v, fstab = %+v", c["mount"], c["fstab"])
	}

	disk = "mnt /dev/disk5s1 /Volumes/My Disk\nfs exfat\n"
	run(t, s, "nas", "check", Input{})
	c = checks(t, s, "nas")
	if c["mount"].Detail != dir+" on /dev/disk5s1 (exfat)" || !strings.Contains(c["fstab"].Detail, "/Volumes/My Disk") {
		t.Fatalf("external disk: mount = %+v, fstab = %+v", c["mount"], c["fstab"])
	}
	if err := s.Preflight(ctx, []string{"data_dir"}); err != nil {
		t.Fatalf("preflight: %v", err)
	}
}
