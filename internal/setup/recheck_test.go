package setup

import (
	"context"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/store"
)

// A done step's failed check stays open in the event log until it passes;
// a step still being set up records nothing.
func TestCheckEvents(t *testing.T) {
	s := newService(t, &fakeDocker{})
	ctx := context.Background()
	d := s.def("usenet")
	open := func() []store.Event {
		ev, err := s.store.Events(ctx, store.EventQuery{Open: true})
		if err != nil {
			t.Fatal(err)
		}
		return ev
	}
	fail := []Check{{Label: "SABnzbd", Status: Fail, Detail: "downloads in progress go to Downloads/incomplete"}}
	sent := 0
	s.Alerts = func(notify.Message) { sent++ }

	s.checkEvents(ctx, d, fail)
	if got := open(); len(got) != 0 {
		t.Fatalf("open for a step not done = %+v", got)
	}
	s.store.SaveSettings(ctx, []store.Setting{{Key: doneKey("usenet"), Value: "true"}}, nil)
	s.checkEvents(ctx, d, fail)
	s.checkEvents(ctx, d, fail)
	if got := open(); len(got) != 1 || got[0].App != "Settings" || got[0].Count != 1 {
		t.Fatalf("open = %+v, want one Settings problem", got)
	}
	// Still failing, but worded differently: the event follows, unsent.
	s.checkEvents(ctx, d, []Check{{Label: "SABnzbd", Status: Fail, Detail: "it has 247 jobs"}})
	if got := open(); len(got) != 1 || got[0].Message != "Usenet: SABnzbd: it has 247 jobs" || sent != 1 {
		t.Fatalf("open = %+v, sent %d", got, sent)
	}
	s.checkEvents(ctx, d, []Check{{Label: "SABnzbd", Status: OK}})
	if got := open(); len(got) != 0 {
		t.Fatalf("open after it passes = %+v", got)
	}
	// Failing again after it passed is news (the same words within 6 hours
	// only count up the earlier event).
	s.checkEvents(ctx, d, []Check{{Label: "SABnzbd", Status: Fail, Detail: "it doesn't answer"}})
	if sent != 2 {
		t.Errorf("failing again sent %d, want 2", sent)
	}
}

// Finished steps are checked once a day, the hour after the backup.
func TestRecheckDaily(t *testing.T) {
	s := newService(t, &fakeDocker{})
	ctx := context.Background()
	s.stack.UpdateGlobal(ctx, map[string]string{"backup_hour": "4"})
	at := func(h int) time.Time { return time.Date(2026, 12, 12, h, 3, 0, 0, time.Local) }
	s.recheckDue(ctx, at(4))
	if got := s.setting(ctx, dailyKey); got != "" {
		t.Fatalf("checked during the backup hour: %q", got)
	}
	s.recheckDue(ctx, at(5))
	if got := s.setting(ctx, dailyKey); got != "2026-12-12" {
		t.Fatalf("not checked at 5: %q", got)
	}
	s.store.SaveSettings(ctx, []store.Setting{{Key: dailyKey, Value: "2026-12-12"}}, nil)
	s.recheckDue(ctx, at(5).Add(30*time.Minute))
	if got := s.setting(ctx, dailyKey); got != "2026-12-12" {
		t.Errorf("checked twice: %q", got)
	}
}

// A failed check's event gets the step action its latest check offers, with
// what it would change; a passing check or an unknown action gets none.
func TestCheckFix(t *testing.T) {
	s := newService(t, &fakeDocker{})
	s.results["apps"] = Step{Checks: []Check{
		{Label: "Radarr", Status: Fail, Detail: "library /data/movies\nqBittorrent category movies-radarr → movies",
			Fix: "connect", Problems: []string{"qBittorrent category movies-radarr → movies"}},
		{Label: "Sonarr", Status: OK, Detail: "library /data/tv", Fix: "connect"},
		{Label: "Bazarr", Status: Fail, Detail: "x", Fix: "nosuch"},
	}}
	act, changes := s.CheckFix("apps", "Apps: Radarr: library /data/movies\nqBittorrent category movies-radarr → movies")
	if act != "connect" || len(changes) != 1 || changes[0] != "qBittorrent category movies-radarr → movies" {
		t.Errorf("Radarr: %q %q", act, changes)
	}
	for _, msg := range []string{"Apps: Sonarr: library /data/tv", "Apps: Bazarr: x", "Apps: Prowlarr: y"} {
		if act, _ := s.CheckFix("apps", msg); act != "" {
			t.Errorf("%s: action %q, want none", msg, act)
		}
	}
	if act, _ := s.CheckFix("nosuch", "Apps: Radarr: "); act != "" {
		t.Errorf("unknown step: action %q", act)
	}
}
