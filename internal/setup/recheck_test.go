package setup

import (
	"context"
	"testing"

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
