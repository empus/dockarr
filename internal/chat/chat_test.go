package chat

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/requests"
)

func joined(lines []string) string { return strings.Join(lines, "\n") }

func TestCommandsInChannel(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	h.say("alice", "alice", "!health")
	got := joined(h.srv.replies("#media"))
	if !strings.HasPrefix(got, "alice: ") || !strings.Contains(got, "Radarr") || !strings.Contains(got, "can't reach qBittorrent") {
		t.Fatalf("health reply:\n%s", got)
	}

	// Strangers may use only the commands anyone may.
	h.say("bob", "", "!health")
	if got := joined(h.srv.replies("bob")); !strings.Contains(got, "Only my users") {
		t.Fatalf("a stranger was told:\n%s", got)
	}
	h.say("bob", "", "!version")
	if got := joined(h.srv.replies("#media")); !strings.Contains(got, "1.2.3") {
		t.Fatalf("version reply:\n%s", got)
	}

	// Typos get a suggestion.
	h.say("alice", "alice", "!helth")
	if got := joined(h.srv.replies("alice")); !strings.Contains(got, "health") {
		t.Fatalf("no suggestion:\n%s", got)
	}

	// Other bots are ignored.
	h.srv.send("@bot;account=alice :alice!u@alice.test PRIVMSG #media :!version")
	if got := h.srv.replies("#media"); len(got) != 0 {
		t.Fatalf("answered a bot: %q", got)
	}
}

func TestRequestSeasonsAsSeerrUser(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.say("alice", "alice", "!request tv severance 2-3")
	got := joined(h.srv.replies("#media"))
	r, as, ok := h.seerr.last()
	if !ok {
		t.Fatalf("no request made; replies:\n%s", got)
	}
	if as != 7 || r.Type != "tv" || r.TvdbID != 11 || !slices.Equal(r.Seasons, []int{2, 3}) {
		t.Fatalf("request = %+v as %d", r, as)
	}
	if !strings.Contains(got, "seasons 2–3") || !strings.Contains(got, "https://seerr.test/tv/1") {
		t.Fatalf("reply:\n%s", got)
	}

	// Season 1 is already there, so asking for it changes nothing.
	h.say("alice", "alice", "!request tv severance s1")
	if got := joined(h.srv.replies("#media")); !strings.Contains(got, "already") {
		t.Fatalf("reply:\n%s", got)
	}

	// Two films match: the bot lists them, and a number picks one.
	h.say("alice", "alice", "!request movie dune")
	if got := joined(h.srv.replies("#media")); !strings.Contains(got, "Which one") || !strings.Contains(got, "1984") {
		t.Fatalf("reply:\n%s", got)
	}
	time.Sleep(2 * time.Second) // one command every two seconds after a burst of three
	h.say("alice", "alice", "!request 2")
	got = joined(h.srv.replies("#media"))
	if r, _, _ := h.seerr.last(); r.Type != "movie" || r.TmdbID != 3 {
		t.Fatalf("picked %+v; reply:\n%s", r, got)
	}
}

func TestRestartNeedsConfirmation(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.say("alice", "alice", "!restart sonarr")
	if got := joined(h.srv.replies("#media")); !strings.Contains(got, "yes") {
		t.Fatalf("no question:\n%s", got)
	}
	h.sys.mu.Lock()
	early := len(h.sys.restarted)
	h.sys.mu.Unlock()
	if early != 0 {
		t.Fatal("restarted before confirming")
	}
	h.say("alice", "alice", "yes")
	h.srv.replies("#media")
	h.sys.mu.Lock()
	defer h.sys.mu.Unlock()
	if !slices.Equal(h.sys.restarted, []string{"sonarr"}) {
		t.Fatalf("restarted %v", h.sys.restarted)
	}
}

func TestAlertsAreBatchedNotices(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.m.Alert(notify.Message{Kind: notify.Problem, Title: "Radarr", Text: "stopped answering"})
	h.m.Alert(notify.Message{Kind: notify.Fixed, Title: "Radarr", Text: "answers again"})
	h.m.Alert(notify.Message{Kind: notify.Problem, Title: "Backups", Text: "failed", Topic: CatBackups}) // not routed here
	h.m.Alert(notify.Message{Kind: notify.Problem, Title: "Bot", Topic: TopicChat})                      // never on IRC
	got := h.srv.replies("#media")
	if len(got) != 0 {
		t.Fatalf("sent before the merge window: %q", got)
	}
	var lines []string
	for len(lines) < 2 {
		l := h.srv.expect("NOTICE #media :")
		lines = append(lines, strings.TrimPrefix(l, "NOTICE #media :"))
	}
	if !strings.Contains(lines[0], "stopped answering") || !strings.Contains(lines[1], "recovered after") {
		t.Fatalf("alerts: %q", lines)
	}
	if more := h.srv.replies("#media"); len(more) != 0 {
		t.Fatalf("unrouted alerts sent: %q", more)
	}
}

func TestRequestsAnnouncedAndAskerTold(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.m.mu.Lock()
	for _, b := range h.m.bots {
		b.mu.Lock()
		b.cfg.Channels[0].Alerts = append(b.cfg.Channels[0].Alerts, CatRequests, CatAvailable)
		b.mu.Unlock()
	}
	h.m.mu.Unlock()
	h.srv.send(":srv 354 dockarr 152 u alice.test alice H alice")
	h.waitAccount("alice")
	req := requests.Request{ID: 5, Type: "movie", Title: "Dune", Year: "1984", Status: "approved", Media: "processing", RequestedBy: "Alice", RequestedByID: 7}
	h.seerr.set([]requests.Request{req})
	h.m.pollRequests(t.Context())
	h.m.news.mu.Lock()
	h.m.news.primed = true
	h.m.news.mu.Unlock()
	req.Media = "available"
	h.seerr.set([]requests.Request{req, {ID: 6, Type: "tv", Title: "Severance", Status: "pending", Media: "pending", RequestedBy: "Bob", Seasons: []int{3}}})
	h.m.pollRequests(t.Context())
	pm := h.srv.expect("PRIVMSG alice :")
	if !strings.Contains(pm, "ready to watch") {
		t.Fatalf("PM: %s", pm)
	}
	notices := h.srv.expect("NOTICE #media :") + "\n" + h.srv.expect("NOTICE #media :")
	if !strings.Contains(notices, "Dune (1984) is ready") || !strings.Contains(notices, "New request") || !strings.Contains(notices, "approve 6") {
		t.Fatalf("notices:\n%s", notices)
	}
}

func TestCategoryOf(t *testing.T) {
	for _, c := range []struct {
		m    notify.Message
		want string
	}{
		{notify.Message{Kind: notify.Repair, Topic: CatVPN}, CatRepairs},
		{notify.Message{Kind: notify.Update}, CatUpdates},
		{notify.Message{Kind: notify.Problem, Topic: CatVPN}, CatVPN},
		{notify.Message{Kind: notify.Problem, Topic: "nonsense"}, CatApps},
		{notify.Message{Kind: notify.Problem}, CatApps},
	} {
		if got := categoryOf(c.m); got != c.want {
			t.Errorf("categoryOf(%+v) = %s, want %s", c.m, got, c.want)
		}
	}
}

func TestPresetsLoad(t *testing.T) {
	ids := map[string]bool{}
	for _, p := range Presets() {
		if ids[p.ID] {
			t.Errorf("preset %s twice", p.ID)
		}
		ids[p.ID] = true
		if p.ID != "custom" && len(p.Servers) == 0 {
			t.Errorf("preset %s has no servers", p.ID)
		}
		if p.Services == "" || p.Accounts == "" {
			t.Errorf("preset %s lacks services or accounts", p.ID)
		}
	}
	for _, want := range []string{"libera", "oftc", "undernet", "quakenet", "efnet", "ircnet", "rizon", "dalnet", "custom"} {
		if !ids[want] {
			t.Errorf("no %s preset", want)
		}
	}
}
