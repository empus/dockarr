package setup

import (
	"context"
	"strings"
	"testing"
)

// A NAS that squashes users: it stores new files as 977:988, and recycle/
// (made by an earlier dockarr through it) belongs to 977:988, so the stack
// as 1000:1000 can't write there. Use the NAS's owner switches PUID/PGID and
// hands incomplete/ on the scratch disk, which dockarr created, to it.
func TestMatchOwner(t *testing.T) {
	ctx := context.Background()
	var created bool
	var handed string
	d := &fakeDocker{
		shell: func(script string) (string, error) {
			switch {
			case strings.Contains(script, `mkdir "$d/incomplete"`):
				if created {
					handed = script
					return "", nil
				}
				created = true
				return "created\n", nil
			case strings.Contains(script, "/proc/self/mounts"):
				return "mnt unas:/var/nfs/shared/data nfs4\ntab unas:/var/nfs/shared/data\n", nil
			}
			return "dir yes\nsrc /dev/sdb1 /dev/sda1\ndf /dev/sdb1 157286400 1024 157285376 1% /scratch\n", nil
		},
		as: func(binds []string, script string) (string, error) {
			if binds[0] == "/scratch:/scratch" {
				return "268435456 bytes (256.0MB) copied, 0.5 seconds, 512.0MB/s\n", nil
			}
			return "dir\ttorrents\trw\t1000:988\ttorrents\n" +
				"dir\ttorrents/tv\trw\t1000:988\ttorrents/tv\n" +
				"dir\ttorrents/movies\trw\t1000:988\ttorrents/movies\n" +
				"dir\ttv\trw\t1000:988\ttv\n" +
				"dir\tmovies\trw\t1000:988\tmovies\n" +
				"dir\trecycle\tro\t977:988\trecycle\n" + `dev 41 41 41 41 41 41
write ok
owner 977:988
read ok
link ok 2 4711 4711
df unas:/x 9663676416 100 5368709120 40% /data
`, nil
		},
	}
	s := newService(t, d)

	if err := run(t, s, "scratch", "prepare", Input{}); err != nil {
		t.Fatal(err)
	}
	run(t, s, "nas", "check", Input{})
	c := checks(t, s, "nas")
	if c["owner"].Status != Warn || c["owner"].Fix != "owner" {
		t.Fatalf("owner = %+v", c["owner"])
	}
	if c["access"].Status != Fail || c["access"].Fix != "owner" || !strings.Contains(c["access"].Detail, "977:988") {
		t.Fatalf("access = %+v (977:988 owns recycle/, so using it fixes this)", c["access"])
	}

	if err := run(t, s, "nas", "owner", Input{}); err != nil {
		t.Fatal(err)
	}
	cfg, _ := s.stack.Config(ctx)
	if cfg.Global["puid"] != "977" || cfg.Global["pgid"] != "988" {
		t.Fatalf("PUID/PGID = %s:%s", cfg.Global["puid"], cfg.Global["pgid"])
	}
	if !strings.Contains(handed, `chown 977:988 "$d/incomplete"`) {
		t.Errorf("incomplete/ wasn't handed to 977:988:\n%s", handed)
	}
	if c := checks(t, s, "scratch"); c["write"].Status != OK {
		t.Errorf("scratch checks weren't re-run: %+v", c["write"])
	}
}

// The NAS's owner is offered for unwritable folders only when it owns them
// or shares their group.
func TestOwnerFixes(t *testing.T) {
	fs := parseFolders("dir\tmovies\tro\t1026:100\tMovies\ndir\ttv\tro\t977:100\ttv\n")
	if ownerFixes("977:988", fs) {
		t.Error("Movies/ belongs to 1026:100, which 977:988 can't write to")
	}
	if !ownerFixes("977:988", fs[1:]) {
		t.Error("977 owns tv/")
	}
}
