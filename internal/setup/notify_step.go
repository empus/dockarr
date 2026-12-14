package setup

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store"
)

// targets are where alerts go, from the settings.
func targets(e *env) notify.Targets {
	return notify.Targets{Discord: e.global("discord_webhook"), PushoverUser: e.global("pushover_user"), PushoverToken: e.global("pushover_token")}
}

// Notify sends an alert to Discord and Pushover, whichever are set up, and
// to the IRC bots. A repair goes to Discord and Pushover only when
// notify_repairs is on (each IRC channel chooses its own categories).
func (s *Service) Notify(ctx context.Context, m notify.Message) error {
	if s.Alerts != nil {
		s.Alerts(m)
	}
	e, err := s.env(ctx)
	if err != nil {
		return err
	}
	if m.Kind == notify.Repair && e.global("notify_repairs") != "true" {
		return nil
	}
	if m.Kind == notify.Problem {
		if u := s.eventsURL(e); u != "" {
			m.Text += "\n\n" + u
		}
	}
	t := targets(e)
	err = s.notifier.Send(ctx, t, m)
	if t.HasDiscord() || t.HasPushover() {
		s.notifyEvent(ctx, err)
	}
	return err
}

// notifyFailsAfter is how many alerts in a row must fail before it's
// recorded, so one network blip isn't.
const notifyFailsAfter = 3

// notifyEvent keeps alerts that can't be delivered open in the event log,
// since nobody hears about it otherwise, and closes it once one is.
func (s *Service) notifyEvent(ctx context.Context, err error) {
	s.mu.Lock()
	if err != nil {
		s.notifyFails++
	} else {
		s.notifyFails = 0
	}
	n := s.notifyFails
	s.mu.Unlock()
	if err != nil && n < notifyFailsAfter {
		return
	}
	var open []store.Event
	if err != nil {
		open = append(open, store.Event{App: "Notifications", Kind: store.EventProblem, Message: "Alerts aren't being delivered: " + err.Error() + ". Check the webhook or keys in Settings → Notifications, and Send a test."})
	}
	if _, _, serr := s.store.SyncEvents(ctx, "notify", open, 24*time.Hour); serr != nil {
		slog.Warn("notification failures not stored", "err", serr)
	}
}

// eventsURL is the Events page on dockarr's name on the domain, where a
// problem's fix is linked, or "" without one.
func (s *Service) eventsURL(e *env) string {
	for _, r := range stack.Routes(s.stack.Catalog(), e.cfg, s.stack.Paths()) {
		if r.ID == "dockarr" {
			return "https://" + r.Host + "/events"
		}
	}
	return ""
}

func (s *Service) testNotify(ctx context.Context, w io.Writer, e *env, _ Input) error {
	t := targets(e)
	if !t.HasDiscord() && !t.HasPushover() {
		return &InputError{"set up Discord or Pushover above first"}
	}
	fmt.Fprintln(w, "Sending a test message")
	return s.notifier.Send(ctx, t, notify.Message{Kind: notify.Test, Title: "dockarr", Text: "Notifications work. dockarr tells you here when something breaks that it can't fix, and when it's over."})
}

// checkNotify checks each target without sending anything.
func (s *Service) checkNotify(ctx context.Context, _ io.Writer, e *env) []Check {
	t := targets(e)
	discord := Check{ID: "discord", Label: "Discord", Status: Skip, Detail: "not set up"}
	if t.HasDiscord() {
		if name, err := s.notifier.WebhookName(ctx, t.Discord); err != nil {
			discord.Status, discord.Detail = Fail, err.Error()
		} else {
			discord.Status, discord.Detail = OK, "posts with the webhook "+name
		}
	}
	pushover := Check{ID: "pushover", Label: "Pushover", Status: Skip, Detail: "not set up"}
	switch {
	case t.HasPushover():
		if devices, err := s.notifier.PushoverDevices(ctx, t); err != nil {
			pushover.Status, pushover.Detail = Fail, err.Error()
		} else {
			pushover.Status, pushover.Detail = OK, "sends to all your devices"
			if len(devices) > 0 {
				pushover.Detail = "sends to " + strings.Join(devices, ", ")
			}
		}
	case t.PushoverUser != "" || t.PushoverToken != "":
		pushover.Status, pushover.Detail = Fail, "set both the user key and the application token"
	}
	out := []Check{discord, pushover}
	switch {
	case discord.Status == Skip && pushover.Status == Skip:
		out = append(out, Check{ID: "none", Label: "Notifications", Status: Warn, Detail: "none set up, so problems only show on the Overview"})
	case discord.Status == OK || pushover.Status == OK:
		what := "problems dockarr can't fix, and when they're over"
		if e.global("notify_repairs") == "true" {
			what += ", and its repairs"
		}
		out = append(out, Check{ID: "events", Label: "What's sent", Status: OK, Detail: what})
		if f, ok := s.wirer.CheckSeerrNotify(ctx); ok {
			out = append(out, Check{ID: f.ID, Label: f.Label, Status: f.Status, Detail: f.Detail, Fix: f.Fix})
		}
	}
	return out
}

// seerrNotify sends Seerr's new requests to the same Discord and Pushover.
func (s *Service) seerrNotify(ctx context.Context, w io.Writer, _ *env, _ Input) error {
	return s.wirer.SeerrNotify(ctx, w)
}
