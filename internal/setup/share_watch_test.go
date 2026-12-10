package setup

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/downloads"
)

// stuckMac is a Mac whose share hangs on writes while stuck is set.
type stuckMac struct{ stuck *bool }

func (m stuckMac) Shell(ctx context.Context, _ io.Writer, script string) (string, error) {
	if *m.stuck && strings.Contains(script, ".dockarr-probe-") {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return "", nil
}
func (m stuckMac) ShellInput(ctx context.Context, w io.Writer, _, script string) (string, error) {
	return m.Shell(ctx, w, script)
}
func (stuckMac) OS() string { return "darwin" }

// When the share stops taking writes, the watch says so and pauses the
// downloads; when it answers again, it says so and resumes them.
func TestWatchShare(t *testing.T) {
	probeTimeout = 50 * time.Millisecond
	t.Cleanup(func() { probeTimeout = 30 * time.Second })
	stuck := false
	s := newService(t, &fakeDocker{})
	s.machine = stuckMac{&stuck}
	ctx := context.Background()
	d := &fakeDownloads{unfinished: []downloads.Download{dl("qbittorrent", "q1"), dl("sabnzbd", "s1")}}
	var notes []string
	round := func() {
		s.mu.Lock()
		s.disks.probed = time.Time{} // a probe is due
		s.mu.Unlock()
		d.calls, notes = nil, nil
		s.WatchShare(ctx, d, func(app, msg string, ok bool) { notes = append(notes, msg) })
	}

	round()
	if len(notes) != 0 || len(d.calls) != 0 || !s.ShareStuck().IsZero() {
		t.Fatalf("a working share: notes %q, calls %q", notes, d.calls)
	}
	stuck = true
	round()
	if s.ShareStuck().IsZero() || len(notes) != 2 || !strings.HasPrefix(notes[0], "Not accepting writes") ||
		!slices.Equal(d.calls, []string{"qbittorrent true q1", "sabnzbd true s1"}) {
		t.Fatalf("stuck: notes %q, calls %q", notes, d.calls)
	}
	stuck = false
	round()
	slices.Sort(d.calls)
	if !s.ShareStuck().IsZero() || len(notes) != 1 || !strings.Contains(notes[0], "resumed") ||
		!slices.Equal(d.calls, []string{"qbittorrent false q1", "sabnzbd false s1"}) {
		t.Fatalf("recovered: notes %q, calls %q", notes, d.calls)
	}
}

// tidy removes only what earlier tests left, by their exact names.
func TestTidy(t *testing.T) {
	dir := t.TempDir()
	mk := func(p string, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old, held := ".dockarr-check-0123456789ab", ".dockarr-check-aaaaaaaaaaaa"
	mk(old+"/a", "x")
	mk(old+"/.nfs.200510aa.d203", "x") // let go of by now
	mk("._"+old, "x")
	mk("._.dockarr-check-cccccccccccc", "x") // its folder is gone
	mk(".dockarr-probe-0123456789ab", "")
	mk(held+"/someone-elses-file", "x") // not a file a test writes: the folder stays
	mk("._"+held, "x")
	mk(".dockarr-checklist", "mine")               // not a test name
	mk(".dockarr-probe-dddddddddddd", "not empty") // a probe file is always empty

	cmd := exec.Command("/bin/sh", "-c", strings.ReplaceAll(tidyFn, "HEX", hex12)+"tidy .")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var left []string
	_ = filepath.WalkDir(dir, func(p string, _ os.DirEntry, _ error) error {
		if p != dir {
			rel, _ := filepath.Rel(dir, p)
			left = append(left, rel)
		}
		return nil
	})
	want := []string{"._" + held, ".dockarr-checklist", ".dockarr-probe-dddddddddddd", held, held + "/someone-elses-file"}
	slices.Sort(want)
	if !slices.Equal(left, want) {
		t.Errorf("left %q, want %q", left, want)
	}
}
