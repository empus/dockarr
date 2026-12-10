package setup

import (
	"context"
	"testing"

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
	s.checkEvents(ctx, d, []Check{{Label: "SABnzbd", Status: OK}})
	if got := open(); len(got) != 0 {
		t.Fatalf("open after it passes = %+v", got)
	}
}
