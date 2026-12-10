package wiring

import (
	"context"
	"net/url"
	"strings"
	"time"
)

// Issue is something an app's own health check reports.
type Issue struct {
	Error   bool // an error, not a warning
	Message string
}

// sabRecent is how far back SABnzbd's warnings count; it keeps them until
// they're cleared, so older ones are history, not news.
const sabRecent = time.Hour

// AppHealth gathers what the running apps' own health checks report:
// Sonarr, Radarr and Prowlarr's health page and SABnzbd's recent warnings.
// It skips what dockarr sets on purpose: no Allowed Hosts (the apps are
// reached by IP and name on the LAN) and no in-app updates (images are
// pinned). It returns each app it could read, by name, with its issues;
// an app that's off, stopped or didn't answer isn't in it.
func (w *Wirer) AppHealth(ctx context.Context) map[string][]Issue {
	r, err := w.start(ctx, nil)
	if err != nil {
		return nil
	}
	out := map[string][]Issue{}
	for _, id := range []string{"sonarr", "radarr", "prowlarr"} {
		if !r.enabled(id) || !r.running(ctx, id) {
			continue
		}
		a, err := r.client(id)
		var health []struct{ Source, Type, Message string }
		if err != nil || a.get(ctx, "/health", &health) != nil {
			continue
		}
		issues := []Issue{}
		for _, h := range health {
			if h.Source == "AllowedHostsCheck" || h.Source == "UpdateCheck" || (h.Type != "error" && h.Type != "warning") {
				continue
			}
			issues = append(issues, Issue{Error: h.Type == "error", Message: h.Message})
		}
		out[r.name(id)] = issues
	}
	if r.enabled(sabnzbd) && r.running(ctx, sabnzbd) {
		if issues, ok := r.sabWarnings(ctx); ok {
			out[r.name(sabnzbd)] = issues
		}
	}
	return out
}

// sabWarnings returns SABnzbd's warnings from the last hour, each once.
func (r *run) sabWarnings(ctx context.Context) ([]Issue, bool) {
	base, err := r.locate(sabnzbd)
	if err != nil {
		return nil, false
	}
	s := sabAPI{http: r.HTTP, base: base}
	if s.key, err = r.sabKey(); err != nil {
		return nil, false
	}
	var res struct {
		Warnings []struct {
			Text string `json:"text"`
			Type string `json:"type"`
			Time int64  `json:"time"`
		} `json:"warnings"`
	}
	if s.call(ctx, url.Values{"mode": {"warnings"}}, &res) != nil {
		return nil, false
	}
	out := []Issue{}
	seen := map[string]bool{}
	since := time.Now().Add(-sabRecent).Unix()
	for _, w := range res.Warnings {
		msg := strings.TrimSpace(w.Text)
		if w.Time < since || msg == "" || seen[msg] {
			continue
		}
		seen[msg] = true
		out = append(out, Issue{Error: strings.EqualFold(w.Type, "error"), Message: msg})
	}
	return out, true
}
