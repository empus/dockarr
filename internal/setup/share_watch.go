package setup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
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
	// recheckEvery is how often it checks after a write failed, until one
	// works: every heal round.
	recheckEvery = 50 * time.Second
	// probeMisses failed checks in a row mean the share is stuck, so one slow
	// moment (the NAS busy flushing a big import) doesn't pause downloads.
	probeMisses = 2
	// probeKind labels the check's helper container (io.dockarr.helper=probe).
	probeKind = "probe"
	// probeStarted is the check's first line, written before it touches the
	// share: the write's time limit starts there, not at docker run.
	probeStarted = "› Testing a write to the share"
	// shareGuardKey holds the downloads paused while the share was stuck, by
	// client, as guardKey does for the scratch disk.
	shareGuardKey = "guard.share_paused"
)

var (
	// probeTimeout is how long the share has to take an empty file.
	probeTimeout = 30 * time.Second
	// probeStart is how long Docker has to start the check's helper.
	probeStart = 2 * time.Minute
)

// errShareStuck means a script on the share didn't finish in time: the NAS
// isn't answering. With a hard NFS mount, whatever was writing stays stuck
// until it does.
var errShareStuck = errors.New("the share isn't answering")

// errProbeStart means Docker didn't start the check's helper in time. While
// Docker answers otherwise, the share is what holds it up: creating the
// container checks the folder it mounts, and that waits for the NAS.
var errProbeStart = errors.New("the write check's helper container didn't start")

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
// the share's root), the cheapest write that shows the share answers. The
// write has probeTimeout from when the script starts, so a slow container
// start isn't mistaken for the share.
func (s *Service) probeShare(ctx context.Context, w io.Writer, e *env) error {
	cd := "cd /data"
	if s.mac() {
		cd = "cd " + host.Quote(e.global("data_dir"))
	}
	script := "echo " + host.Quote(probeStarted) + " >&2\n" + cd + " || exit 1\n" + resolveFn + `T=$(resolve ` +
		host.Quote(e.global("torrents_dir")) + `)
base=.
if [ -n "$T" ] && [ -w "$T" ]; then base=$T; fi
f="$base/` + testName("probe") + `"
: > "$f" && rm -f "$f" "$base/._${f##*/}"`

	pctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	started := &marker{line: []byte(probeStarted), seen: make(chan struct{})}
	startLimit, writeLimit := probeStart, probeTimeout
	go func() {
		select {
		case <-pctx.Done():
			return
		case <-time.After(startLimit):
			cancel(errProbeStart)
			return
		case <-started.seen:
		}
		select {
		case <-pctx.Done():
		case <-time.After(writeLimit):
			cancel(fmt.Errorf("%w (no answer in %s)", errShareStuck, writeLimit))
		}
	}()
	out := io.Writer(started)
	if w != nil {
		out = io.MultiWriter(w, started)
	}
	var err error
	if s.mac() {
		_, err = s.machine.Shell(pctx, out, script)
	} else {
		_, err = host.As(pctx, s.docker, out, probeKind, e.user, []string{e.global("data_dir") + ":/data"}, script)
	}
	if cause := context.Cause(pctx); err != nil && cause != nil && ctx.Err() == nil {
		return cause
	}
	return err
}

// marker closes seen once line has been written to it.
type marker struct {
	line []byte
	seen chan struct{}
	once sync.Once
	mu   sync.Mutex
	tail []byte
}

func (m *marker) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tail = append(m.tail, p...)
	if bytes.Contains(m.tail, m.line) {
		m.once.Do(func() { close(m.seen) })
	}
	if n := len(m.tail) - len(m.line); n > 0 {
		m.tail = m.tail[n:] // enough to find a line split across writes
	}
	return len(p), nil
}

// probing reports whether an earlier check's helper is still running, its
// write unfinished. It keeps a stuck share from collecting hung containers.
func (s *Service) probing(ctx context.Context) bool {
	if s.mac() {
		return false
	}
	out, err := s.docker.Run(ctx, nil, "ps", "-q", "--filter", "label=io.dockarr.helper="+probeKind)
	return err == nil && strings.TrimSpace(out) != ""
}

// shareCheck says what's wrong with the share, or "" when it takes writes.
// certain is set when one check is enough to tell; known is false when the
// check says nothing about it.
func (s *Service) shareCheck(ctx context.Context, e *env) (why string, certain, known bool) {
	if why := s.shareUnmounted(ctx, e); why != "" {
		return why, true, true
	}
	failed, known, err := s.writeFails(ctx, e)
	switch {
	case failed:
		return fmt.Sprintf("Not accepting writes (%d checks in a row): %s Apps that write to it hang until it answers.", probeMisses, stuckDetail(e)), false, true
	case err != nil:
		why, certain := shareFault(err, e.global("data_dir"))
		return why, certain, why != ""
	}
	return "", false, known
}

// writeFails checks a write to the share. known is false when the check says
// nothing about it: not set up (the Media share step says why), Docker
// didn't start the helper, or the write failed with err.
func (s *Service) writeFails(ctx context.Context, e *env) (failed, known bool, err error) {
	if s.probing(ctx) {
		slog.Warn("self-heal: an earlier write check on the share still hasn't finished")
		return true, true, nil
	}
	if !s.mac() && !s.helperImage(ctx) {
		return false, false, nil
	}
	start := time.Now()
	err = s.probeShare(ctx, nil, e)
	took := time.Since(start).Round(time.Second)
	switch {
	case errors.Is(err, errShareStuck):
		slog.Warn("self-heal: a write check on the share didn't finish", "err", err)
		return true, true, nil
	case errors.Is(err, errProbeStart):
		if s.dockerAnswers(ctx) {
			slog.Warn("self-heal: Docker answers but couldn't start the write check, so the share is holding it up", "err", err)
			return true, true, nil
		}
		slog.Warn("self-heal: skipped a write check on the share: Docker isn't answering", "err", err)
		return false, false, nil
	case err != nil:
		return false, false, err
	case took > 10*time.Second:
		slog.Info("self-heal: a write check on the share was slow", "took", took)
	}
	return false, true, nil
}

// helperImage makes sure the helper image is here, downloading it if not, so
// the check's time limits don't count a download.
func (s *Service) helperImage(ctx context.Context) bool {
	if _, err := s.docker.Run(ctx, nil, "image", "inspect", "--format", "{{.Id}}", host.HelperImage); err == nil {
		return true
	}
	pctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if _, err := s.docker.Run(pctx, nil, "pull", host.HelperImage); err != nil {
		slog.Warn("self-heal: skipped a write check on the share: can't download the helper image", "err", err)
		return false
	}
	return true
}

// dockerAnswers reports whether Docker replies within 10 seconds.
func (s *Service) dockerAnswers(ctx context.Context) bool {
	tctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := s.docker.Run(tctx, nil, "version", "--format", "{{.Server.Version}}")
	return err == nil
}

// helperAge is how long a stopped helper container stays before TidyHelpers
// removes it, so one that's only starting is left alone.
const helperAge = "10m"

// TidyHelpers removes dockarr's helper containers (labelled io.dockarr.helper)
// that aren't running: ones Docker created but never started, because
// creating them waited on a stalled share until dockarr gave up (--rm removes
// only containers that ran), or that exited and weren't removed.
func (s *Service) TidyHelpers(ctx context.Context) {
	tctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	out, err := s.docker.Run(tctx, nil, "container", "prune", "--force",
		"--filter", "label=io.dockarr.helper", "--filter", "until="+helperAge)
	if err != nil {
		slog.Warn("self-heal: remove dockarr's stopped helper containers", "err", err)
		return
	}
	if n := strings.Count(strings.TrimSpace(strings.SplitN(out, "Total reclaimed", 2)[0]), "\n"); n > 0 {
		slog.Info("self-heal: removed dockarr's stopped helper containers", "count", n)
	}
}

// WatchShare checks every few minutes that the share takes writes. A NAS can
// keep answering reads while writes hang, and every app writing to the share
// then hangs with it. After probeMisses failed checks in a row (rechecked
// every heal round), it tells you and pauses the downloads, so fewer moves
// and imports get stuck; it keeps checking every round, and when a write
// works again it says so and resumes the ones it paused, even if dockarr
// restarted in between.
func (s *Service) WatchShare(ctx context.Context, d Downloads, note Note) {
	e, err := s.env(ctx)
	if err != nil || e.global("data_dir") == "" {
		return
	}
	s.mu.Lock()
	stuck := !s.disks.stuck.IsZero()
	every := probeEvery
	if stuck || s.disks.misses > 0 {
		every = recheckEvery
	}
	due := time.Since(s.disks.probed) >= every
	if due {
		s.disks.probed = time.Now()
	}
	s.mu.Unlock()
	if due {
		why, certain, known := s.shareCheck(ctx, e)
		if !known {
			return
		}
		failed := why != ""
		s.mu.Lock()
		if failed {
			s.disks.misses++
		} else {
			s.disks.misses = 0
		}
		now := failed && (stuck || certain || s.disks.misses >= probeMisses)
		switch {
		case now && !stuck:
			s.disks.stuck = time.Now()
		case !now && stuck:
			s.disks.stuck = time.Time{}
		}
		if now {
			s.disks.why = why
		}
		s.mu.Unlock()
		if !failed {
			s.remountApps(ctx, e, note)
		}
		// What it paused is saved, so a restart while the share was stuck
		// (an upgrade, say) still resumes them once a write works.
		had := len(s.pausedBy(ctx, shareGuardKey)) > 0
		if !failed && (stuck || had) {
			msg := "Accepting writes again."
			if err := s.resumeDownloads(ctx, d, shareGuardKey, guardKey); err != nil {
				msg += " Resuming the downloads dockarr paused failed: " + err.Error()
			} else if had {
				msg += " dockarr resumed the downloads it paused."
			}
			note(shareName, msg, true)
			return
		}
		if now && !stuck {
			note(shareName, why, false)
		}
		stuck = now
	}
	if stuck {
		// New downloads too, as they arrive.
		if n, err := s.pauseDownloads(ctx, d, shareGuardKey); err != nil {
			note(shareName, "Can't be written to, and pausing the downloads failed: "+err.Error(), false)
		} else if n > 0 {
			note(shareName, fmt.Sprintf("Can't be written to, so dockarr paused %d download%s. They resume once it can.",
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
