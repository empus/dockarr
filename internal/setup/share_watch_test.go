package setup

import (
	"context"
	"errors"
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

// stuckMac is a Mac whose share hangs on writes while stuck is set. A check
// says it started after delay; with noStart it never does.
type stuckMac struct {
	stuck   *bool
	delay   time.Duration
	noStart bool
}

func (m stuckMac) Shell(ctx context.Context, w io.Writer, script string) (string, error) {
	if script == "mount" {
		return "nas:/media on /data (nfs, nodev, nosuid, mounted by root)\n", nil
	}
	if !strings.Contains(script, ".dockarr-probe-") {
		return "", nil
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(m.delay):
	}
	if m.noStart {
		<-ctx.Done()
		return "", ctx.Err()
	}
	io.WriteString(w, probeStarted+"\n")
	if *m.stuck {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return "", nil
}
func (m stuckMac) ShellInput(ctx context.Context, w io.Writer, _, script string) (string, error) {
	return m.Shell(ctx, w, script)
}
func (stuckMac) OS() string { return "darwin" }

// shortProbes makes the write check's limits test-sized.
func shortProbes(t *testing.T) {
	probeTimeout, probeStart = 50*time.Millisecond, 200*time.Millisecond
	t.Cleanup(func() { probeTimeout, probeStart = 30*time.Second, 2*time.Minute })
}

// When the share stops taking writes for two checks in a row, the watch says
// so and pauses the downloads; when it answers again, it says so and resumes
// them.
func TestWatchShare(t *testing.T) {
	shortProbes(t)
	stuck := false
	s := newService(t, &fakeDocker{})
	s.machine = stuckMac{stuck: &stuck}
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
	if len(notes) != 0 || len(d.calls) != 0 || !s.ShareStuck().IsZero() {
		t.Fatalf("one failed check is only a suspicion: notes %q, calls %q", notes, d.calls)
	}
	s.mu.Lock()
	s.disks.probed = time.Now().Add(-recheckEvery)
	s.mu.Unlock()
	s.WatchShare(ctx, d, func(app, msg string, ok bool) { notes = append(notes, msg) })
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

// Downloads paused before a restart are resumed by the first working check
// after it, though the new process never saw the share stuck.
func TestWatchShareAfterRestart(t *testing.T) {
	shortProbes(t)
	stuck := false
	s := newService(t, &fakeDocker{})
	s.machine = stuckMac{stuck: &stuck}
	ctx := context.Background()
	s.savePaused(ctx, shareGuardKey, map[string][]string{"sabnzbd": {"00025a6d-0cd9-4712-8393-690f82c9dd19"}})
	d := &fakeDownloads{}
	var notes []string
	s.WatchShare(ctx, d, func(app, msg string, ok bool) { notes = append(notes, msg) })
	if !slices.Equal(d.calls, []string{"sabnzbd false 00025a6d-0cd9-4712-8393-690f82c9dd19"}) ||
		len(notes) != 1 || !strings.Contains(notes[0], "resumed") || len(s.pausedBy(ctx, shareGuardKey)) != 0 {
		t.Fatalf("notes %q, calls %q", notes, d.calls)
	}
}

// A helper that's slow to start isn't the share's fault: the write's limit
// counts from when the check starts, and one that never starts says nothing.
func TestProbeStart(t *testing.T) {
	shortProbes(t)
	stuck := false
	s := newService(t, &fakeDocker{})
	ctx := context.Background()
	e, err := s.env(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s.machine = stuckMac{stuck: &stuck, delay: 120 * time.Millisecond}
	if err := s.probeShare(ctx, nil, e); err != nil {
		t.Fatalf("slow start, quick write: %v", err)
	}
	s.machine = stuckMac{stuck: &stuck, noStart: true}
	if err := s.probeShare(ctx, nil, e); !errors.Is(err, errProbeStart) {
		t.Fatalf("never started: %v", err)
	}
	if failed, known, _ := s.writeFails(ctx, e); failed || known {
		t.Fatalf("never started counts as failed %v, known %v", failed, known)
	}
}

// On Linux, an earlier check's helper still running means its write hasn't
// finished: that's a failed check, without starting another helper.
func TestProbeStillRunning(t *testing.T) {
	ran := false
	s := newService(t, &fakeDocker{
		other: func(args []string) (string, error) {
			if args[0] == "ps" {
				return "abc123\n", nil
			}
			return "", errors.New("unexpected")
		},
		as: func([]string, string) (string, error) { ran = true; return "", nil },
	})
	e, err := s.env(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if failed, known, _ := s.writeFails(context.Background(), e); !failed || !known || ran {
		t.Fatalf("failed %v, known %v, started another %v", failed, known, ran)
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

// On Linux, a helper that never starts while Docker answers means the share
// is holding Docker up: a failed check. If Docker doesn't answer either, the
// check says nothing.
func TestProbeNeverStarts(t *testing.T) {
	shortProbes(t)
	answers := true
	s := newService(t, &fakeDocker{
		// Stuck being created until dockarr gives up and kills docker run.
		as: func([]string, string) (string, error) {
			time.Sleep(2 * probeStart)
			return "", errors.New("signal: killed")
		},
		other: func(args []string) (string, error) {
			switch {
			case args[0] == "ps", args[0] == "image":
				return "", nil
			case args[0] == "version" && answers:
				return "29.1.0", nil
			}
			return "", errors.New("no answer")
		},
	})
	e, err := s.env(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if failed, known, _ := s.writeFails(context.Background(), e); !failed || !known {
		t.Fatalf("Docker answers: failed %v, known %v", failed, known)
	}
	answers = false
	if failed, known, _ := s.writeFails(context.Background(), e); failed || known {
		t.Fatalf("Docker doesn't answer: failed %v, known %v", failed, known)
	}
}

// The clean-up removes only dockarr's helpers, and only ones stopped for a
// while.
func TestTidyHelpers(t *testing.T) {
	var got []string
	s := newService(t, &fakeDocker{other: func(args []string) (string, error) {
		got = args
		return "Deleted Containers:\nabc\ndef\n\nTotal reclaimed space: 0B\n", nil
	}})
	s.TidyHelpers(context.Background())
	want := []string{"container", "prune", "--force", "--filter", "label=io.dockarr.helper", "--filter", "until=" + helperAge}
	if !slices.Equal(got, want) {
		t.Fatalf("ran %q", got)
	}
}
