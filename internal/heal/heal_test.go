package heal

import "testing"

// Repeats merge into one event, moved to the top with a count; the list is capped.
func TestEvents(t *testing.T) {
	j := &Job{}
	j.note("VPN", "pinned", true)
	j.note("qBittorrent", "synced", true)
	j.note("VPN", "pinned", true)
	ev, _ := j.Events()
	if len(ev) != 2 || ev[0].Message != "pinned" || ev[0].Count != 2 || ev[1].Count != 1 {
		t.Fatalf("events = %+v", ev)
	}
	for i := range keep + 10 {
		j.note("Sonarr", string(rune('a'+i%26))+string(rune('a'+i/26)), false)
	}
	if ev, _ := j.Events(); len(ev) != keep {
		t.Fatalf("kept %d events, want %d", len(ev), keep)
	}
}
