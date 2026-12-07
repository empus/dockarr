package setup

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/downloads"
)

type fakeDownloads struct {
	unfinished []downloads.Download
	calls      []string
}

func (f *fakeDownloads) Unfinished(context.Context) ([]downloads.Download, error) {
	return f.unfinished, nil
}

func (f *fakeDownloads) SetPaused(_ context.Context, client string, ids []string, pause bool) error {
	f.calls = append(f.calls, fmt.Sprintf("%s %v %s", client, pause, strings.Join(ids, ",")))
	return nil
}

func dl(client, id string) downloads.Download { return downloads.Download{Client: client, ID: id} }

// The guard pauses what's unfinished at the pause level, keeps pausing new
// ones, and resumes exactly what it paused below the resume level.
func TestGuard(t *testing.T) {
	used := 0
	s := newService(t, &fakeDocker{other: func(args []string) (string, error) {
		if slices.Equal(args, []string{"exec", "qbittorrent", "df", "-Pk", "/scratch"}) {
			return fmt.Sprintf("Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sdb 1000 %d %d %d%% /scratch\n", used*10, 1000-used*10, used), nil
		}
		return "", fmt.Errorf("unexpected %v", args)
	}})
	ctx := context.Background()
	d := &fakeDownloads{}
	var notes []string
	round := func(pct int) {
		used, d.calls, notes = pct, nil, nil
		s.Guard(ctx, d, func(app, msg string, ok bool) { notes = append(notes, fmt.Sprint(ok)) })
	}

	d.unfinished = []downloads.Download{dl("qbittorrent", "q1"), dl("qbittorrent", "q2"), dl("sabnzbd", "s1")}
	round(80)
	if len(d.calls) != 0 {
		t.Fatalf("paused below 85%%: %q", d.calls)
	}
	round(90)
	if !slices.Equal(d.calls, []string{"qbittorrent true q1,q2", "sabnzbd true s1"}) || !slices.Equal(notes, []string{"false"}) {
		t.Fatalf("at 90%%: calls %q, notes %q", d.calls, notes)
	}
	// You resumed q1, and Sonarr sent q3: both are paused again.
	d.unfinished = []downloads.Download{dl("qbittorrent", "q1"), dl("qbittorrent", "q3")}
	round(91)
	if !slices.Equal(d.calls, []string{"qbittorrent true q1,q3"}) {
		t.Fatalf("calls %q", d.calls)
	}
	round(75) // between the levels: nothing changes
	if len(d.calls) != 0 || len(notes) != 0 {
		t.Fatalf("at 75%%: calls %q, notes %q", d.calls, notes)
	}
	round(60)
	slices.Sort(d.calls)
	if !slices.Equal(d.calls, []string{"qbittorrent false q1,q2,q3", "sabnzbd false s1"}) || !slices.Equal(notes, []string{"true"}) {
		t.Fatalf("at 60%%: calls %q, notes %q", d.calls, notes)
	}
	if len(s.pausedBy(ctx, guardKey)) != 0 {
		t.Error("the paused list wasn't cleared")
	}
	round(60)
	if len(d.calls) != 0 {
		t.Fatalf("resumed twice: %q", d.calls)
	}
}
