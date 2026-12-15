package setup

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/wiring"
)

const (
	checkedKey   = "version.checked" // the dockarr version whose checks last ran after an upgrade
	dailyKey     = "checks.daily"    // the day every finished step's checks last ran
	recheckAfter = 2 * time.Minute   // after start, so the apps are up
	busyRetry    = time.Minute
)

// RecheckAfterUpgrade runs, once per new dockarr version, the checks of
// every step that's done. A new version can expect more of a step than
// the one that set it up (a folder moved, a setting added); the checks
// only read, and failures go to the event log and notifications, where
// they stay until the step's checks pass. It changes nothing.
func (s *Service) RecheckAfterUpgrade(ctx context.Context) {
	if s.Self.Version == "" || s.setting(ctx, checkedKey) == s.Self.Version {
		return
	}
	select {
	case <-ctx.Done():
		return
	case <-time.After(recheckAfter):
	}
	if !s.checkDone(ctx) {
		return
	}
	if err := s.store.SaveSettings(ctx, []store.Setting{{Key: checkedKey, Value: s.Self.Version}}, nil); err != nil {
		slog.Warn("checks after the upgrade not recorded", "err", err)
	}
	slog.Info("checked every finished step after the upgrade", "version", s.Self.Version)
}

// RecheckDaily runs every finished step's checks once a day, the hour after
// the backup, so what breaks while nobody looks (a certificate that didn't
// renew, a revoked token, the tunnel, Plex's sign-in, the clock) reaches the
// event log and notifications, with the step's fix, until ctx ends.
func (s *Service) RecheckDaily(ctx context.Context) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.recheckDue(ctx, now)
		}
	}
}

func (s *Service) recheckDue(ctx context.Context, now time.Time) {
	hour := 5
	if e, err := s.env(ctx); err == nil {
		hour = (e.globalInt("backup_hour") + 1) % 24
	}
	today := now.Format(time.DateOnly)
	if now.Hour() != hour || s.setting(ctx, dailyKey) == today {
		return
	}
	if err := s.store.SaveSettings(ctx, []store.Setting{{Key: dailyKey, Value: today}}, nil); err != nil {
		return
	}
	if s.checkDone(ctx) {
		slog.Info("checked every finished step", "day", today)
	}
}

// checkDone runs the checks of every step that's done, waiting out a
// running task. It reports whether it got through them.
func (s *Service) checkDone(ctx context.Context) bool {
	steps, _, err := s.Steps(ctx)
	if err != nil {
		slog.Warn("checks not run", "err", err)
		return false
	}
	for _, st := range steps {
		if !st.Done || st.Skipped {
			continue
		}
		for {
			run, err := s.Prepare(st.ID, "check", Input{})
			if errors.Is(err, ErrBusy) {
				select {
				case <-ctx.Done():
					return false
				case <-time.After(busyRetry):
				}
				continue
			}
			if err == nil {
				_ = run(ctx, io.Discard)
			}
			break
		}
	}
	return ctx.Err() == nil
}

// checkEvents keeps a done step's failed checks open in the event log
// (and sends each once), and closes them when they pass. A step still
// being set up has its own list in Settings, so it records nothing.
func (s *Service) checkEvents(ctx context.Context, d *stepDef, checks []Check) {
	var open []store.Event
	var labels []string // "Step: Check: " of each failed check
	if s.setting(ctx, doneKey(d.id)) == "true" {
		for _, c := range checks {
			if c.Status == Fail {
				label := d.title + ": " + c.Label + ": "
				labels = append(labels, label)
				open = append(open, store.Event{App: "Settings", Kind: store.EventProblem, Message: label + c.Detail})
			}
		}
	}
	opened, closed, err := s.store.SyncEvents(ctx, "checks/"+d.id, open, 6*time.Hour)
	if err != nil {
		slog.Warn("failed checks not stored", "step", d.id, "err", err)
		return
	}
	// A check that was already failing and now says something else (a
	// count changed, a new version words it differently) isn't news.
	still := func(e store.Event) bool {
		return slices.ContainsFunc(labels, func(l string) bool {
			return strings.HasPrefix(e.Message, l) && slices.ContainsFunc(closed, func(c store.Event) bool { return strings.HasPrefix(c.Message, l) })
		})
	}
	for _, e := range opened {
		if e.Count == 1 && !still(e) {
			m := notify.Message{Kind: notify.Problem, Title: "Settings → " + d.title, Text: e.Message}
			if err := s.Notify(ctx, m); err != nil {
				slog.Warn("notification not sent", "err", err)
			}
		}
	}
}

// setting is a stored setting's value, or "".
func (s *Service) setting(ctx context.Context, key string) string {
	rows, _ := s.store.Settings(ctx)
	for _, r := range rows {
		if r.Key == key {
			return r.Value
		}
	}
	return ""
}

// CheckFix is what a failed check's event can repair on its own: the app
// (the check's ID) and those of its latest problems that have a repair.
// Empty when the step has no repairs, hasn't been checked since dockarr
// started, or the check passes now.
func (s *Service) CheckFix(step, message string) (app string, problems []wiring.Problem) {
	d := s.def(step)
	if d == nil || d.actions["repair"] == nil {
		return "", nil
	}
	s.mu.Lock()
	st := s.results[step]
	s.mu.Unlock()
	for _, c := range st.Checks {
		if c.Status == Fail && strings.HasPrefix(message, d.title+": "+c.Label+": ") {
			for _, p := range c.Problems {
				if p.Repair != "" {
					problems = append(problems, p)
				}
			}
			if problems != nil {
				return c.ID, problems
			}
		}
	}
	return "", nil
}
