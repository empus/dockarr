package setup

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store"
)

// fakeImages is a Docker host with images and a system disk whose free space
// grows by what's removed.
type fakeImages struct {
	list    [][4]string // repo, tag, id, size
	removed []string
	used    int64 // KiB used on /
	total   int64
}

func (f *fakeImages) docker() *fakeDocker {
	return &fakeDocker{
		shell: func(script string) (string, error) {
			var out strings.Builder
			for range strings.Count(script, "df -Pk") {
				fmt.Fprintf(&out, "/dev/sda1 %d %d %d %d%% /\n", f.total, f.used, f.total-f.used, f.used*100/f.total)
			}
			return out.String(), nil
		},
		other: func(args []string) (string, error) {
			switch {
			case args[0] == "info":
				return "/var/lib/docker\n", nil
			case args[0] == "image" && args[1] == "ls":
				var out strings.Builder
				for _, i := range f.list {
					fmt.Fprintf(&out, "%s\t%s\t%s\n", i[0], i[1], i[2])
				}
				return out.String(), nil
			case args[0] == "image" && args[1] == "inspect":
				var out strings.Builder
				for _, i := range f.list {
					if slices.Contains(args, i[2]) {
						fmt.Fprintf(&out, "%s\t%s\n", i[2], i[3])
					}
				}
				return out.String(), nil
			case args[0] == "image" && args[1] == "rm":
				ref := args[2]
				if ref == "lscr.io/linuxserver/sonarr:4.0.1" {
					return "", fmt.Errorf("image is being used by stopped container abc")
				}
				f.removed = append(f.removed, ref)
				f.list = slices.DeleteFunc(f.list, func(i [4]string) bool {
					if i[0]+":"+i[1] == ref || i[2] == ref {
						var n int64
						fmt.Sscan(i[3], &n)
						f.used -= n / 1024
						return true
					}
					return false
				})
				return "", nil
			}
			return "", nil
		},
	}
}

// Old versions of the stack's images and dockarr's go; the running ones,
// the rollback target, a pending update, dockarr's previous release and
// anything that isn't dockarr's stay.
func TestPruneImages(t *testing.T) {
	f := &fakeImages{total: 50 << 20, used: 20 << 20}
	s := newService(t, f.docker())
	ctx := context.Background()
	on := true
	s.stack.UpdateService(ctx, "sonarr", &on, nil)
	s.stack.UpdateService(ctx, "radarr", &on, nil)
	son, rad := runs(s, "sonarr"), runs(s, "radarr")
	s.upd.updates = []Update{{App: "radarr", Current: rad, Latest: "5.3.0"}}
	s.Self.Version = "v0.1.8"
	saveRollback(t, s, Rollback{App: "sonarr", From: "4.0.2", To: son})
	f.list = [][4]string{
		{"lscr.io/linuxserver/sonarr", son, "sha256:s3", "300000000"},
		{"lscr.io/linuxserver/sonarr", "4.0.2", "sha256:s2", "300000000"},
		{"lscr.io/linuxserver/sonarr", "4.0.1", "sha256:s1", "300000000"}, // a stopped container uses it
		{"lscr.io/linuxserver/sonarr", "4.0.0", "sha256:s0", "300000000"},
		{"lscr.io/linuxserver/sonarr", "<none>", "sha256:sx", "100000000"},
		{"lscr.io/linuxserver/radarr", rad, "sha256:r2", "300000000"},
		{"lscr.io/linuxserver/radarr", "5.3.0", "sha256:r3", "300000000"},
		{"lscr.io/linuxserver/radarr", "5.1.0", "sha256:r1", "300000000"},
		{"ghcr.io/empus/dockarr", "v0.1.8", "sha256:d8", "50000000"},
		{"ghcr.io/empus/dockarr", "v0.1.7", "sha256:d7", "50000000"},
		{"ghcr.io/empus/dockarr", "v0.1.6", "sha256:d6", "50000000"},
		{"ghcr.io/empus/dockarr", "v0.1.9", "sha256:d9", "50000000"},
		{"postgres", "16", "sha256:p", "400000000"},
		{"lscr.io/linuxserver/sonarr", "old-alias", "sha256:s3", "300000000"}, // the same image as the running one
	}
	freed, err := s.PruneImages(ctx, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"lscr.io/linuxserver/sonarr:4.0.0", "sha256:sx", "lscr.io/linuxserver/radarr:5.1.0", "ghcr.io/empus/dockarr:v0.1.6", "lscr.io/linuxserver/sonarr:old-alias"}
	slices.Sort(want)
	slices.Sort(f.removed)
	if !slices.Equal(f.removed, want) {
		t.Errorf("removed %q, want %q", f.removed, want)
	}
	if freed != 300000000+100000000+300000000+50000000 {
		t.Errorf("freed %d", freed)
	}
}

// runs is the tag an app runs.
func runs(s *Service, id string) string {
	mf, _ := s.stack.Catalog().Get(id)
	return stack.TagOf(mf, nil, s.stack.Paths().Arch)
}

func saveRollback(t *testing.T, s *Service, rb Rollback) {
	t.Helper()
	raw := fmt.Sprintf(`{"app":%q,"from":%q,"to":%q}`, rb.App, rb.From, rb.To)
	if err := s.store.SaveSettings(context.Background(), []store.Setting{{Key: rollbackKey(rb.App), Value: raw}}, nil); err != nil {
		t.Fatal(err)
	}
}

// Past 85% full, old images are removed by themselves; if it's still full,
// you're told what uses the space, and again once it's back.
func TestWatchSystem(t *testing.T) {
	f := &fakeImages{total: 50 << 20, used: 45 << 20} // 90%
	s := newService(t, f.docker())
	ctx := context.Background()
	on := true
	s.stack.UpdateService(ctx, "sonarr", &on, nil)
	f.list = [][4]string{
		{"lscr.io/linuxserver/sonarr", runs(s, "sonarr"), "sha256:s3", "300000000"},
		{"lscr.io/linuxserver/sonarr", "4.0.0", "sha256:s0", "1073741824"},
	}
	var notes []string
	note := func(app, msg string, ok bool) { notes = append(notes, fmt.Sprintf("%t %s: %s", ok, app, msg)) }
	s.watchSystem(ctx, note)
	if len(notes) != 2 || !strings.Contains(notes[0], "true System disk: Over 85% full, so dockarr removed old versions") || !strings.HasPrefix(notes[1], "false System disk: / (dockarr's data and Docker) is 88% full") {
		t.Fatalf("full: %q", notes)
	}
	if st, _ := s.Storage(ctx); len(st.System) != 1 || !slices.Equal(st.System[0].Holds, []string{holdData, holdDocker}) || st.SystemUse == nil {
		t.Errorf("storage: %+v", st.System)
	}
	s.watchSystem(ctx, note)
	if len(notes) != 2 {
		t.Errorf("told twice: %q", notes)
	}
	f.used = 30 << 20
	s.watchSystem(ctx, note)
	if len(notes) != 3 || !strings.HasPrefix(notes[2], "true System disk: Below 85% full again") {
		t.Errorf("back: %q", notes)
	}
}

// A backup that doesn't fit stops before it starts, after removing old
// images didn't free enough.
func TestRoomFor(t *testing.T) {
	f := &fakeImages{total: 50 << 20, used: 45 << 20} // 5 GiB free
	s := newService(t, f.docker())
	ctx := context.Background()
	if err := s.roomFor(ctx, io.Discard, map[string]int64{holdData: 2 << 30}, "Backing up"); err != nil {
		t.Errorf("fits: %v", err)
	}
	err := s.roomFor(ctx, io.Discard, map[string]int64{holdData: 4 << 30}, "Backing up")
	if err == nil || !strings.Contains(err.Error(), "Backing up needs about 6.4 GB free on / (dockarr's data and Docker), and it has 5.4 GB") {
		t.Errorf("doesn't fit: %v", err)
	}
}
