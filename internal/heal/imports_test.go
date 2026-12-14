package heal

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/downloads"
	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/store"
)

type fakeDownloads struct {
	stuck   []downloads.Stuck
	cleared []downloads.Imported
}

func (fakeDownloads) Unfinished(context.Context) ([]downloads.Download, error) { return nil, nil }
func (fakeDownloads) SetPaused(context.Context, string, []string, bool) error  { return nil }
func (f *fakeDownloads) Stuck(context.Context) ([]downloads.Stuck, error)      { return f.stuck, nil }
func (f *fakeDownloads) ClearImported(context.Context) ([]downloads.Imported, error) {
	return f.cleared, nil
}

// Each held download is sent once; one that's held again after it cleared
// is sent again.
func TestWatchImports(t *testing.T) {
	var mu sync.Mutex
	var sent []notify.Message
	d := &fakeDownloads{}
	j := &Job{dl: d, notify: func(_ context.Context, m notify.Message) error {
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, m)
		return nil
	}}
	film := downloads.Stuck{App: downloads.Radarr, ID: "a", Title: "Film (2024)", Release: "Le.Film.2024", Messages: []string{"matched by ID"}}
	count := func() int {
		time.Sleep(50 * time.Millisecond) // sent in the background
		mu.Lock()
		defer mu.Unlock()
		return len(sent)
	}
	d.stuck = []downloads.Stuck{film}
	j.watchImports(context.Background())
	j.watchImports(context.Background())
	if n := count(); n != 1 {
		t.Fatalf("sent %d, want 1", n)
	}
	if m := sent[0]; m.Title != "Radarr" || m.Kind != notify.Problem || !strings.Contains(m.Text, "Film (2024) needs you") || !strings.Contains(m.Text, "Le.Film.2024") {
		t.Errorf("message = %+v", m)
	}
	d.stuck = nil
	j.watchImports(context.Background())
	d.stuck = []downloads.Stuck{film}
	j.watchImports(context.Background())
	if n := count(); n != 2 {
		t.Errorf("sent %d after it was held again, want 2", n)
	}
}

// A download cleared once is a repair. If it's back after Sonarr restarts,
// even after dockarr restarted too, it's a problem that names where to
// delete it, and stays open when Sonarr works again.
func TestClearImportedCameBack(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	var mu sync.Mutex
	var sent []notify.Message
	send := func(_ context.Context, m notify.Message) error {
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, m)
		return nil
	}
	ep := downloads.Imported{App: downloads.Sonarr, ID: "sabnzbd_nzo_1", Client: downloads.Sab, Title: "Curb Your Enthusiasm S08E07", Release: "Curb.S08E07.720p"}
	d := &fakeDownloads{cleared: []downloads.Imported{ep}}
	j := &Job{dl: d, store: st, notify: send}
	j.clearImported(ctx)
	d.cleared = nil
	j.clearImported(ctx)

	j = &Job{dl: d, store: st, notify: send} // dockarr restarts
	d.cleared = []downloads.Imported{ep}
	j.clearImported(ctx)
	j.note("Sonarr", "Answering again.", true)
	time.Sleep(50 * time.Millisecond) // sent in the background

	open, err := st.Events(ctx, store.EventQuery{Open: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 || !strings.Contains(open[0].Message, "Curb.S08E07.720p came back to its queue after dockarr cleared it on ") ||
		!strings.Contains(open[0].Message, "delete it from SABnzbd's history") {
		t.Fatalf("open = %+v", open)
	}
	mu.Lock()
	defer mu.Unlock()
	kinds := []notify.Kind{}
	for _, m := range sent {
		kinds = append(kinds, m.Kind)
	}
	// the repair, the problem, and Sonarr answering, which isn't "fixed";
	// sent in the background, so in any order
	slices.Sort(kinds)
	if want := []notify.Kind{notify.Problem, notify.Repair, notify.Repair}; !slices.Equal(kinds, want) {
		t.Errorf("sent kinds %v: %+v", kinds, sent)
	}
}
