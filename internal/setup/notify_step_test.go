package setup

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/store"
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

	// Alerts that keep failing are kept open in the event log until one works.
	open := func() []store.Event {
		ev, _ := s.store.Events(ctx, store.EventQuery{Source: "notify", Open: true})
		return ev
	}
	s.stack.UpdateGlobal(ctx, map[string]string{"discord_webhook": "https://discord.com/api/webhooks/2/gone"})
	for range notifyFailsAfter - 1 {
		s.Notify(ctx, notify.Message{Kind: notify.Problem, Title: "x"})
	}
	if len(open()) != 0 {
		t.Fatal("recorded before failing three times")
	}
	s.Notify(ctx, notify.Message{Kind: notify.Problem, Title: "x"})
	if ev := open(); len(ev) != 1 || !strings.HasPrefix(ev[0].Message, "Alerts aren't being delivered") {
		t.Fatalf("open = %+v", ev)
	}
	s.stack.UpdateGlobal(ctx, map[string]string{"discord_webhook": "https://discord.com/api/webhooks/1/tok"})
	s.Notify(ctx, notify.Message{Kind: notify.Problem, Title: "x"})
	if ev := open(); len(ev) != 0 {
		t.Errorf("still open after one worked: %+v", ev)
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

// An app Docker couldn't start is reported with Docker's reason and started
// again, at most hourly; one stopped on purpose isn't.
func TestWatchAppsStartFailed(t *testing.T) {
	var started []string
	startErr := errors.New("port is already allocated")
	s := newService(t, &fakeDocker{other: func(args []string) (string, error) {
		switch args[0] {
		case "ps":
			return "sonarr\texited\tExited (128) 1 minute ago\nradarr\texited\tExited (0) 1 minute ago", nil
		case "inspect":
			if slices.Contains(args, "sonarr") {
				return "driver failed programming external connectivity: Bind for 0.0.0.0:8989 failed: port is already allocated\n", nil
			}
			return "\n", nil
		case "start":
			started = append(started, args[1])
			return "", startErr
		}
		return "", nil
	}})
	ctx := context.Background()
	for _, id := range []string{"sonarr", "radarr"} {
		on := true
		s.stack.UpdateService(ctx, id, &on, nil)
	}
	var notes []string
	note := func(app, msg string, ok bool) { notes = append(notes, fmt.Sprintf("%t %s: %s", ok, app, msg)) }
	s.WatchApps(ctx, note)
	s.WatchApps(ctx, note)
	if len(notes) != 1 || !strings.HasPrefix(notes[0], "false Sonarr: Didn't start: driver failed programming") || !slices.Equal(started, []string{"sonarr"}) {
		t.Fatalf("notes %q, started %q", notes, started)
	}
	s.WatchApps(ctx, note)
	if len(started) != 1 {
		t.Errorf("started again within the hour: %q", started)
	}
	s.appsStarted["sonarr"] = time.Time{}
	startErr = nil
	s.WatchApps(ctx, note)
	if len(notes) != 2 || !strings.HasPrefix(notes[1], "true Sonarr: Started again") {
		t.Errorf("notes %q", notes)
	}
}
