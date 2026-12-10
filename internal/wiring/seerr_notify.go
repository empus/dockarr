package wiring

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

// seerrTypes are the Seerr notifications dockarr turns on: a request
// waiting for approval (2), a failed one (16), one approved automatically
// (128) and a new issue (256). Whether a request that's ready to watch
// (seerrAvailable) is sent too follows the notify_available setting.
const (
	seerrTypes     = 2 | 16 | 128 | 256
	seerrAvailable = 8
)

// seerrTypesFor is the kinds an agent should send: what it sends now (or
// seerrTypes when it's off), with seerrAvailable as notify_available says.
func seerrTypesFor(have seerrAgentState, g map[string]string) int {
	types := have.Types
	if !have.Enabled || types == 0 {
		types = seerrTypes
	}
	if g["notify_available"] == "false" {
		return types &^ seerrAvailable
	}
	return types | seerrAvailable
}

// seerrAgent is one of Seerr's notification agents, and what dockarr
// gives it.
type seerrAgent struct {
	name, path string
	options    func(g map[string]string) map[string]any // nil when dockarr has no target for it
	same       func(have map[string]any, g map[string]string) bool
}

var seerrAgents = []seerrAgent{
	{"Discord", "/settings/notifications/discord",
		func(g map[string]string) map[string]any {
			if g["discord_webhook"] == "" {
				return nil
			}
			return map[string]any{"webhookUrl": g["discord_webhook"], "botUsername": "Seerr", "enableMentions": false}
		},
		func(have map[string]any, g map[string]string) bool { return have["webhookUrl"] == g["discord_webhook"] }},
	{"Pushover", "/settings/notifications/pushover",
		func(g map[string]string) map[string]any {
			if g["pushover_user"] == "" || g["pushover_token"] == "" {
				return nil
			}
			return map[string]any{"accessToken": g["pushover_token"], "userToken": g["pushover_user"]}
		},
		func(have map[string]any, g map[string]string) bool {
			return have["accessToken"] == g["pushover_token"] && have["userToken"] == g["pushover_user"]
		}},
}

type seerrAgentState struct {
	Enabled bool           `json:"enabled"`
	Types   int            `json:"types"`
	Options map[string]any `json:"options"`
}

// seerrNotify points Seerr's Discord and Pushover notifications at the ones
// set up in Settings → Notifications, so new requests arrive there with Seerr's
// links. Which kinds Seerr sends is set when dockarr turns one on; after
// that only "available" follows notify_available, and your other choices in
// Seerr stay. An agent dockarr has nothing for is left alone.
func (r *run) seerrNotify(ctx context.Context, out io.Writer, a api) error {
	for _, ag := range seerrAgents {
		opts := ag.options(r.cfg.Global)
		if opts == nil {
			continue
		}
		var have seerrAgentState
		if err := a.get(ctx, ag.path, &have); err != nil {
			return fmt.Errorf("read Seerr's %s notifications: %w", ag.name, err)
		}
		types := seerrTypesFor(have, r.cfg.Global)
		if have.Enabled && ag.same(have.Options, r.cfg.Global) && have.Types == types {
			continue
		}
		fmt.Fprintf(out, "  Seerr sends new requests to your %s", ag.name)
		if types&seerrAvailable != 0 {
			fmt.Fprint(out, ", and requests that are ready to watch")
		}
		fmt.Fprintln(out)
		if err := a.send(ctx, http.MethodPost, ag.path, map[string]any{"enabled": true, "types": types, "options": opts}); err != nil {
			return fmt.Errorf("set Seerr's %s notifications: %w", ag.name, err)
		}
	}
	return nil
}

// SeerrNotify sends Seerr's notifications to the same Discord and Pushover
// as dockarr's.
func (w *Wirer) SeerrNotify(ctx context.Context, out io.Writer) error {
	r, err := w.start(ctx, nil)
	if err != nil {
		return err
	}
	a, err := r.seerr()
	if err != nil {
		return err
	}
	return r.seerrNotify(ctx, out, a)
}

// CheckSeerrNotify reports whether Seerr sends its notifications to the
// same places; ok is false when Seerr is off or nothing is set up.
func (w *Wirer) CheckSeerrNotify(ctx context.Context) (f Finding, ok bool) {
	r, err := w.start(ctx, nil)
	if err != nil || !r.enabled("seerr") {
		return f, false
	}
	f = Finding{ID: "seerr", Label: "Seerr's requests", Status: OK, Detail: "new requests come here too, with Seerr's links"}
	a, err := r.seerr()
	set := false
	for _, ag := range seerrAgents {
		if ag.options(r.cfg.Global) == nil {
			continue
		}
		set = true
		var have seerrAgentState
		if err == nil {
			err = a.get(ctx, ag.path, &have)
		}
		if err != nil {
			f.Status, f.Detail = Warn, "can't read Seerr's notifications: "+err.Error()
			return f, true
		}
		if !have.Enabled || !ag.same(have.Options, r.cfg.Global) {
			f.Status, f.Detail, f.Fix = Warn, "Seerr doesn't send new requests to your "+ag.name+" yet", "seerr"
		} else if have.Types != seerrTypesFor(have, r.cfg.Global) {
			f.Status, f.Detail, f.Fix = Warn, "Seerr's "+ag.name+" messages for requests ready to watch don't match your setting", "seerr"
		}
	}
	return f, set
}
