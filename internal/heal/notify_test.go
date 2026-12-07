package heal

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/notify"
)

// A problem is sent once while it lasts, then that it's over; a repair
// only the first time.
func TestAlerts(t *testing.T) {
	var mu sync.Mutex
	var sent []string
	j := &Job{notify: func(_ context.Context, m notify.Message) error {
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, map[notify.Kind]string{notify.Problem: "problem", notify.Fixed: "fixed", notify.Repair: "repair"}[m.Kind]+" "+m.Title+": "+m.Text)
		return nil
	}}
	j.note("Sonarr", "Unhealthy.", false)
	j.note("Sonarr", "Unhealthy.", false)
	j.note("Sonarr", "Unhealthy.", false)
	j.note("Sonarr", "Working again.", true)
	j.note("Sonarr", "Unhealthy.", false) // again, within the merge window
	j.note("qBittorrent", "set its port", true)
	j.note("qBittorrent", "set its port", true)

	want := []string{
		"problem Sonarr: Unhealthy.",
		"fixed Sonarr: Working again.",
		"problem Sonarr: Unhealthy.",
		"repair qBittorrent: set its port",
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		n := len(sent)
		mu.Unlock()
		if n >= len(want) || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // nothing more arrives
	mu.Lock()
	defer mu.Unlock()
	// Sends run in the background, so compare as sets of counts.
	count := map[string]int{}
	for _, s := range sent {
		count[s]++
	}
	if len(sent) != len(want) || count[want[0]] != 2 || count[want[1]] != 1 || count[want[3]] != 1 {
		t.Fatalf("sent %q, want %q", sent, want)
	}
}
