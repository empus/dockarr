package heal

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/store/sqlite"
	"github.com/empus/dockarr/internal/wiring"
)

func testStore(t *testing.T) store.Store {
	t.Helper()
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// A problem stays open until something of the same app works again; a
// restart closes what was open, and a repeat reopens the same event.
func TestEventLog(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	j := &Job{store: st}
	open := func() []store.Event {
		ev, err := st.Events(ctx, store.EventQuery{Open: true})
		if err != nil {
			t.Fatal(err)
		}
		return ev
	}
	j.note("Sonarr", "Unhealthy.", false)
	j.note("Radarr", "Unhealthy.", false)
	if got := open(); len(got) != 2 {
		t.Fatalf("open = %+v", got)
	}
	j.note("Sonarr", "Working again.", true)
	if got := open(); len(got) != 1 || got[0].App != "Radarr" {
		t.Fatalf("open after fix = %+v", got)
	}
	all, _ := st.Events(ctx, store.EventQuery{})
	if all[0].Kind != store.EventFixed {
		t.Fatalf("newest = %+v, want the fix", all[0])
	}

	j = &Job{store: st} // dockarr restarts
	j.startEvents(ctx)
	if got := open(); len(got) != 0 {
		t.Fatalf("open after restart = %+v", got)
	}
	j.note("Radarr", "Unhealthy.", false)
	if got := open(); len(got) != 1 || got[0].Count != 2 {
		t.Fatalf("open after it's reported again = %+v, want the same event reopened", got)
	}
}

// Each app's health issues are opened and closed as its health check
// changes; an app that wasn't read keeps its own.
func TestWatchHealth(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	j := &Job{store: st}
	j.watchHealth(ctx, map[string][]wiring.Issue{
		"Sonarr":  {{Error: true, Message: "No download client is available"}, {Message: "Disk is low"}},
		"SABnzbd": {{Message: "Server timed out"}},
	})
	j.watchHealth(ctx, map[string][]wiring.Issue{"Sonarr": {{Message: "Disk is low"}}})
	got, _ := st.Events(ctx, store.EventQuery{Open: true})
	if len(got) != 2 {
		t.Fatalf("open = %+v, want Sonarr's warning and SABnzbd's", got)
	}
	for _, e := range got {
		if e.Kind != store.EventWarning {
			t.Fatalf("open = %+v, want the error closed", got)
		}
	}
}
