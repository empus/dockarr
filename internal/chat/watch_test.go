package chat

import (
	"strings"
	"testing"
	"time"
)

// watch links to what Plex has, and search lists it first.
func TestWatchLinksToPlex(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	h.say("alice", "alice", "!search dune")
	got := joined(h.srv.replies("#media"))
	if i, j := strings.Index(got, "2021"), strings.Index(got, "1984"); i < 0 || j < 0 || i > j || !strings.Contains(got, "watch 1") {
		t.Fatalf("search reply:\n%s", got)
	}
	time.Sleep(2 * time.Second) // one command every two seconds after a burst
	h.say("alice", "alice", "!watch 1")
	if got := joined(h.srv.replies("#media")); !strings.Contains(got, "https://plex.test/dune") {
		t.Fatalf("watch 1:\n%s", got)
	}
	time.Sleep(2 * time.Second)
	h.say("alice", "alice", "!play severance")
	if got := joined(h.srv.replies("#media")); !strings.Contains(got, "isn't in Plex") || !strings.Contains(got, "request tv Severance") {
		t.Fatalf("play severance:\n%s", got)
	}
}

// A command that needs arguments explains itself without them, and user
// works in a channel.
func TestUsageWithoutArguments(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	h.say("alice", "alice", "!user")
	if got := joined(h.srv.replies("#media")); !strings.Contains(got, "user add <nick|account>") {
		t.Fatalf("user reply:\n%s", got)
	}
	h.say("alice", "alice", "!approve")
	if got := joined(h.srv.replies("#media")); !strings.Contains(got, "approve <request id>") {
		t.Fatalf("approve reply:\n%s", got)
	}
	h.say("alice", "alice", "!user info alice")
	got := joined(h.srv.replies("#media"))
	for _, want := range []string{"alice ───", "Role", "admin", "Seerr user", "Accounts"} {
		if !strings.Contains(got, want) {
			t.Fatalf("user info lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Mask") || strings.Contains(got, "none") {
		t.Fatalf("user info shows what isn't set:\n%s", got)
	}
	time.Sleep(2 * time.Second) // one command every two seconds after a burst
	h.say("alice", "alice", "!user list")
	if got := joined(h.srv.replies("#media")); !strings.Contains(got, "alice") || strings.Contains(got, "private message") {
		t.Fatalf("user list reply:\n%s", got)
	}
}
