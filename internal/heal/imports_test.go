package heal

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/downloads"
	"github.com/empus/dockarr/internal/notify"
)

type fakeDownloads struct{ stuck []downloads.Stuck }

func (fakeDownloads) Unfinished(context.Context) ([]downloads.Download, error) { return nil, nil }
func (fakeDownloads) SetPaused(context.Context, string, []string, bool) error  { return nil }
func (f *fakeDownloads) Stuck(context.Context) ([]downloads.Stuck, error)      { return f.stuck, nil }
func (fakeDownloads) ClearImported(context.Context) ([]downloads.Imported, error) {
	return nil, nil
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
