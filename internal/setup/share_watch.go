package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/empus/dockarr/internal/host"
)

const (
	// shareTimeout limits any script on the share, e.g. the Media share
	// step's checks.
	shareTimeout = 2 * time.Minute
	// probeEvery is how often the self-heal job checks that the share takes
	// writes. Each check creates and removes one empty file.
	probeEvery = 5 * time.Minute
	// shareGuardKey holds the downloads paused while the share was stuck, by
	// client, as guardKey does for the scratch disk.
	shareGuardKey = "guard.share_paused"
)

// probeTimeout is how long the share has to take an empty file.
var probeTimeout = 30 * time.Second

// errShareStuck means a script on the share didn't finish in time: the NAS
// isn't answering. With a hard NFS mount, whatever was writing stays stuck
// until it does.
var errShareStuck = errors.New("the share isn't answering")

// stuckDetail explains a share or disk that stopped taking writes.
func stuckDetail(e *env) string {
	if e.local() {
		return "the data folder didn't take an empty test file within 30 seconds, so its disk isn't accepting writes. " +
			"Check the disk (is it full, read-only or failing? dmesg shows disk errors)."
	}
	return stuckNAS
}

const stuckNAS = "the share didn't take an empty test file within 30 seconds, so the NAS isn't accepting writes. " +
	"Check the NAS (its pools, disks and file service) or restart it. On a Mac, if it still hangs once the NAS is fine, " +
	"unmount the share (sudo umount -f) and mount it again."

// probeShare creates and removes an empty file in the downloads folder (or
// the share's root), the cheapest write that shows the share answers.
func (s *Service) probeShare(ctx context.Context, w io.Writer, e *env) error {
	_, err := s.onShareFor(ctx, w, e, probeTimeout, resolveFn+`T=$(resolve `+host.Quote(e.global("torrents_dir"))+`)
base=.
if [ -n "$T" ] && [ -w "$T" ]; then base=$T; fi
f="$base/`+testName("probe")+`"
: > "$f" && rm -f "$f" "$base/._${f##*/}"`)
	return err
}

// WatchShare checks every few minutes that the share takes writes. A NAS can
// keep answering reads while writes hang, and every app writing to the share
// then hangs with it. When the share stops answering, it tells you and pauses
// the downloads (so fewer moves and imports get stuck); when it answers again,
// it says so and resumes the ones it paused.
func (s *Service) WatchShare(ctx context.Context, d Downloads, note Note) {
	e, err := s.env(ctx)
	if err != nil || e.global("data_dir") == "" {
		return
	}
	s.mu.Lock()
	due := time.Since(s.disks.probed) >= probeEvery
	stuck := !s.disks.stuck.IsZero()
	if due {
		s.disks.probed = time.Now()
	}
	s.mu.Unlock()
	if due {
		err := s.probeShare(ctx, nil, e)
		if err != nil && !errors.Is(err, errShareStuck) {
			return // not mounted or not set up: the Media share step says why
		}
		now := err != nil
		s.mu.Lock()
		switch {
		case now && !stuck:
			s.disks.stuck = time.Now()
		case !now && stuck:
			s.disks.stuck = time.Time{}
		}
		s.mu.Unlock()
		if !now && stuck {
			msg := "Accepting writes again."
			had := len(s.pausedBy(ctx, shareGuardKey)) > 0
			if err := s.resumeDownloads(ctx, d, shareGuardKey, guardKey); err != nil {
				msg += " Resuming the downloads dockarr paused failed: " + err.Error()
			} else if had {
				msg += " dockarr resumed the downloads it paused."
			}
			note(shareName, msg, true)
			return
		}
		if now && !stuck {
			note(shareName, "Not accepting writes: "+stuckDetail(e)+" Apps that write to it hang until it answers.", false)
		}
		stuck = now
	}
	if stuck {
		// New downloads too, as they arrive.
		if n, err := s.pauseDownloads(ctx, d, shareGuardKey); err != nil {
			note(shareName, "Not accepting writes, and pausing the downloads failed: "+err.Error(), false)
		} else if n > 0 {
			note(shareName, fmt.Sprintf("Not accepting writes, so dockarr paused %d download%s. They resume when it answers again.",
				n, plural(n)), false)
		}
	}
}

// ShareStuck is since when the share hasn't accepted writes; zero while it does.
func (s *Service) ShareStuck() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.disks.stuck
}
