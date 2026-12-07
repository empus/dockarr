package setup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/notify"
)

func TestNotifyStep(t *testing.T) {
	posts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/hooks/1/tok" && r.Method == http.MethodGet:
			w.Write([]byte(`{"name":"alerts"}`))
		case r.URL.Path == "/hooks/1/tok":
			posts++
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"errors":["application token is invalid"]}`))
		}
	}))
	defer srv.Close()
	s := newService(t, &fakeDocker{})
	s.notifier = notify.Client{HTTP: srv.Client(), DiscordAPI: srv.URL + "/hooks/", PushoverAPI: srv.URL + "/po/"}
	ctx := context.Background()
	check := func() map[string]Check {
		if err := run(t, s, "notify", "check", Input{}); err != nil {
			t.Fatal(err)
		}
		return checks(t, s, "notify")
	}

	if c := check(); c["none"].Status != Warn || c["discord"].Status != Skip {
		t.Fatalf("nothing set up: %+v", c)
	}
	if err := run(t, s, "notify", "test", Input{}); err == nil {
		t.Error("a test with nothing set up should fail")
	}

	if err := s.stack.UpdateGlobal(ctx, map[string]string{"discord_webhook": "https://discord.com/api/webhooks/1/tok", "pushover_user": "u"}); err != nil {
		t.Fatal(err)
	}
	c := check()
	if c["discord"].Status != OK || !strings.Contains(c["discord"].Detail, "alerts") || c["pushover"].Status != Fail || c["events"].Status != OK {
		t.Fatalf("checks = %+v", c)
	}
	if posts != 0 {
		t.Fatal("checks posted to Discord")
	}
	s.stack.UpdateGlobal(ctx, map[string]string{"pushover_token": "bad"})
	if c := check(); !strings.Contains(c["pushover"].Detail, "token is invalid") {
		t.Errorf("pushover = %+v", c["pushover"])
	}

	// Repairs are sent only when asked for; problems always.
	s.stack.UpdateGlobal(ctx, map[string]string{"pushover_user": "", "pushover_token": ""})
	s.Notify(ctx, notify.Message{Kind: notify.Repair, Title: "x"})
	s.Notify(ctx, notify.Message{Kind: notify.Problem, Title: "x"})
	s.stack.UpdateGlobal(ctx, map[string]string{"notify_repairs": "true"})
	s.Notify(ctx, notify.Message{Kind: notify.Repair, Title: "x"})
	if posts != 2 {
		t.Errorf("posts = %d, want 2", posts)
	}
}

// An app is reported after two rounds unhealthy or restarting, once, and
// again when it works; a stopped app isn't.
func TestWatchApps(t *testing.T) {
	ps := ""
	s := newService(t, &fakeDocker{other: func(args []string) (string, error) {
		if args[0] == "ps" {
			return ps, nil
		}
		return "", nil
	}})
	ctx := context.Background()
	for _, id := range []string{"sonarr", "radarr"} {
		on := true
		if err := s.stack.UpdateService(ctx, id, &on, nil); err != nil {
			t.Fatal(err)
		}
	}
	var notes []string
	note := func(app, msg string, ok bool) { notes = append(notes, app+": "+msg) }
	round := func(lines ...string) { ps = strings.Join(lines, "\n"); s.WatchApps(ctx, note) }

	round("sonarr\trunning\tUp 3 minutes (unhealthy)", "radarr\trestarting\tRestarting (1) 5 seconds ago", "lidarr\trestarting\tRestarting")
	if len(notes) != 0 {
		t.Fatalf("reported after one round: %q", notes)
	}
	round("sonarr\trunning\tUp 4 minutes (unhealthy)", "radarr\trestarting\tRestarting (1) 5 seconds ago")
	round("sonarr\trunning\tUp 5 minutes (unhealthy)", "radarr\texited\tExited (0) 1 second ago")
	round("sonarr\trunning\tUp 1 second (health: starting)", "radarr\texited\tExited (0) 1 minute ago")
	round("sonarr\trunning\tUp 1 minute (healthy)", "radarr\texited\tExited (0) 2 minutes ago")
	want := []string{"Sonarr: Unhealthy", "Radarr: Keeps restarting", "Sonarr: Working again."}
	if len(notes) != len(want) {
		t.Fatalf("notes = %q", notes)
	}
	for i, w := range want {
		if !strings.HasPrefix(notes[i], w) {
			t.Errorf("note %d = %q, want %q…", i, notes[i], w)
		}
	}
}
