package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// A NAS that squashes users stores every new file as its own user, whatever
// user writes it. The stack then works best as that user, so the apps own
// what they write; "Use the NAS's owner" switches PUID/PGID to it.

// setShareOwner remembers what the NAS stored the last check's test file as,
// when that isn't the stack user ("" otherwise).
func (s *Service) setShareOwner(owner string) {
	s.mu.Lock()
	s.shareOwner = owner
	s.mu.Unlock()
}

// ownerFixes reports whether running as the NAS's owner would let the stack
// write to every folder it can't write to now: it owns them or shares their
// group.
func ownerFixes(owner string, fs []folder) bool {
	uid, gid, _ := strings.Cut(owner, ":")
	for _, f := range fs {
		if f.state != "ro" {
			continue
		}
		fu, fg, _ := strings.Cut(f.owner, ":")
		if fu != uid && fg != gid {
			return false
		}
	}
	return true
}

// matchOwner sets PUID/PGID to what the NAS stores new files as, hands the
// scratch disk's folders to that user if dockarr created them, and re-runs
// the scratch disk's checks. The media share's checks run after it.
func (s *Service) matchOwner(ctx context.Context, w io.Writer, e *env, _ Input) error {
	s.mu.Lock()
	owner := s.shareOwner
	s.mu.Unlock()
	uid, gid, ok := strings.Cut(owner, ":")
	if !ok {
		return errors.New("the checks haven't found what the NAS stores new files as; run them first")
	}
	if err := s.stack.UpdateGlobal(ctx, map[string]string{"puid": uid, "pgid": gid}); err != nil {
		return fmt.Errorf("save PUID/PGID: %w", err)
	}
	fmt.Fprintf(w, "The stack now runs as %s (was %s). Apps already running switch at the next apply.\n", owner, e.user)

	fresh, err := s.env(ctx)
	if err != nil {
		return err
	}
	dir := fresh.global("scratch_dir")
	for _, name := range scratchFolders(fresh) {
		if !s.scratchMade(ctx, dir, name) {
			fmt.Fprintf(w, "dockarr didn't create %s/%s, so it leaves its owner alone; the scratch checks below say whether the stack can write to it.\n", dir, name)
			continue
		}
		if err := s.prepareFolder(ctx, w, fresh, name); err != nil {
			return fmt.Errorf("hand the scratch folder to %s: %w", owner, err)
		}
	}
	fmt.Fprintln(w, "Checking the scratch disk…")
	checks := s.checkScratch(ctx, w, fresh)
	now := time.Now()
	s.mu.Lock()
	s.results["scratch"] = Step{Checks: checks, CheckedAt: &now}
	s.mu.Unlock()
	return nil
}
