package setup

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/downloads"
)

// A NAS share that isn't mounted, or is read-only, pauses downloads at the
// first check and says how to fix it; once it's mounted, an app that still
// sees the folder underneath is restarted.
func TestShareMountWatch(t *testing.T) {
	mounted, readOnly := false, false
	var restarted []string
	d := &fakeDocker{
		shell: func(script string) (string, error) {
			switch {
			case strings.Contains(script, "/etc/fstab"):
				if mounted {
					return "mnt nas:/media nfs\ntab nas:/media\n", nil
				}
				return "mnt \ntab nas:/media\n", nil
			case strings.Contains(script, "/proc/self/mounts' && df") || strings.Contains(script, "END {exit !found}"):
				return "nas:/media 9000000000 100 8999999900 1% /data\n", nil
			}
			return "", nil
		},
		as: func(_ []string, script string) (string, error) {
			if readOnly {
				return "", errors.New("exit status 1: sh: can't create ./.dockarr-probe-0123456789ab: Read-only file system")
			}
			return "", nil
		},
		other: func(args []string) (string, error) {
			switch {
			case args[0] == "exec" && slices.Contains(args, "df"):
				if slices.Contains(args, "sonarr") {
					return "Filesystem 1K-blocks Used Available Use% Mounted on\n/dev/sda1 58000000 30000000 28000000 52% /data\n", nil
				}
				return "Filesystem 1K-blocks Used Available Use% Mounted on\nnas:/media 9000000000 100 8999999900 1% /data\n", nil
			case args[0] == "restart":
				restarted = append(restarted, args[1])
			case args[0] == "ps":
				return "", nil
			}
			return "", nil
		},
	}
	s := newService(t, d)
	ctx := context.Background()
	s.stack.UpdateGlobal(ctx, map[string]string{"data_dir": "/data"})
	dl := &fakeDownloads{unfinished: []downloads.Download{{Client: "sabnzbd", ID: "s1"}}}
	var notes []string
	round := func() {
		s.mu.Lock()
		s.disks.probed = time.Time{}
		s.mu.Unlock()
		dl.calls, notes = nil, nil
		s.WatchShare(ctx, dl, func(app, msg string, ok bool) { notes = append(notes, app+": "+msg) })
	}

	round()
	if s.ShareStuck().IsZero() || len(notes) < 1 || !strings.Contains(notes[0], "Not mounted: nothing is mounted at /data") ||
		!slices.Equal(dl.calls, []string{"sabnzbd true s1"}) {
		t.Fatalf("unmounted: notes %q, calls %q", notes, dl.calls)
	}
	if st, _ := s.Storage(ctx); !strings.HasPrefix(st.StuckWhy, "Not mounted") {
		t.Errorf("stuckWhy = %q", st.StuckWhy)
	}
	mounted = true
	round()
	if !s.ShareStuck().IsZero() || !slices.Equal(restarted, []string{"sonarr"}) ||
		!slices.ContainsFunc(notes, func(n string) bool { return strings.HasPrefix(n, "Sonarr: It saw the folder under /data") }) {
		t.Fatalf("mounted: notes %q, restarted %q", notes, restarted)
	}
	round()
	if len(restarted) != 1 {
		t.Errorf("restarted again within the hour: %q", restarted)
	}
	readOnly = true
	round()
	if s.ShareStuck().IsZero() || len(notes) < 1 || !strings.HasPrefix(notes[0], "Media share: Read-only: the share at /data refuses writes") {
		t.Fatalf("read-only: notes %q", notes)
	}
}
