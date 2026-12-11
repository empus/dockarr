package wiring

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Sonarr, Radarr and Prowlarr put a failing download client or indexer on a
// backoff that grows with each failure, up to a day, so a short outage can
// leave one disabled long after its cause is gone. A successful test clears
// the backoff, and a failed one lengthens it. So the self-heal job tests one
// only once what it depends on is confirmed to work, and at most once per
// interval; and it stops testing a tracker whose login fails, since every
// test signs in and trackers lock accounts after failed logins.

const (
	clientEvery  = 10 * time.Minute // download clients: a local test
	appIdxEvery  = time.Hour        // Sonarr/Radarr's Prowlarr indexers: a search through Prowlarr
	trackerEvery = 6 * time.Hour    // Prowlarr's trackers: a sign-in at the site
)

// loginTrouble matches a site's answer to a wrong, expired or locked login.
var loginTrouble = regexp.MustCompile(`(?i)pass ?key|password|username|log ?in|sign ?in|unauthori[sz]ed|forbidden|credential|locked|captcha|cookie|api ?key|too many`)

// healState remembers when each provider was last tested.
type healState struct {
	mu    sync.Mutex
	tried map[string]time.Time
	login map[int]string // Prowlarr indexers whose last test failed to sign in → the site's answer

	sabRunning time.Time // when SABnzbd's queue was last seen running (sab_heal.go)

	answered   map[string]bool // apps that answered once (answer_watch.go)
	unanswered map[string]int  // checks in a row each app didn't answer
}

// due reports whether key wasn't tried within every, and marks it tried.
func (h *healState) due(key string, every time.Duration) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tried == nil {
		h.tried = map[string]time.Time{}
	}
	if time.Since(h.tried[key]) < every {
		return false
	}
	h.tried[key] = time.Now()
	return true
}

// Heal is the apps' part of the self-heal job (see the package comment of
// heal): it re-tests what Sonarr, Radarr and Prowlarr have put on backoff
// once its dependency works, adds back a download client missing from
// Sonarr or Radarr once the apps were connected (wired), turns on new Live
// TV channels, resumes SABnzbd after it paused itself for lack of space and
// moves its download folder to the scratch disk (sab_heal.go), and has Plex
// scan for requests already on disk (plex_scan.go). qbitOK says qBittorrent's API answers.
func (w *Wirer) Heal(ctx context.Context, qbitOK, wired bool, note func(app, msg string, ok bool)) {
	r, err := w.start(ctx, nil)
	if err != nil {
		return
	}
	failing, prowlarrOK := map[int]bool{}, false
	if r.enabled("prowlarr") && r.running(ctx, "prowlarr") {
		if a, err := r.client("prowlarr"); err == nil {
			failing, err = r.healTrackers(ctx, a, note)
			prowlarrOK = err == nil
		}
	}
	for _, id := range []string{"sonarr", "radarr"} {
		if !r.enabled(id) || !r.running(ctx, id) {
			continue
		}
		a, err := r.client(id)
		var health []struct{ Source, Message string }
		if err != nil || a.get(ctx, "/health", &health) != nil {
			continue
		}
		if wired {
			r.healClients(ctx, a, id, qbitOK, note)
		}
		tested := false
		sabOK := func() bool { return r.enabled(sabnzbd) && r.running(ctx, sabnzbd) && r.answers(ctx, sabnzbd) == nil }
		for _, h := range health {
			switch {
			case h.Source == "DownloadClientStatusCheck":
				up := map[string]bool{"QBittorrent": qbitOK}
				if strings.Contains(h.Message, "SABnzbd") {
					up["Sabnzbd"] = sabOK()
				}
				tested = r.retest(ctx, a, id, "downloadclient", h.Message, clientEvery, func(p provider) bool {
					impl, _ := p["implementation"].(string)
					return up[impl]
				}, note) || tested
			case (h.Source == "IndexerStatusCheck" || h.Source == "IndexerLongTermStatusCheck") && prowlarrOK:
				tested = r.retest(ctx, a, id, "indexer", h.Message, appIdxEvery, func(p provider) bool {
					pid, ok := prowlarrIndexer(p)
					return ok && !failing[pid]
				}, note) || tested
			}
		}
		if tested {
			refreshHealth(ctx, a)
		}
	}
	if wired && r.enabled(sabnzbd) && r.running(ctx, sabnzbd) {
		r.healSab(ctx, note)
	}
	r.healChannels(ctx, note)
	r.scanWaiting(ctx, note)
}

// healClients adds qBittorrent or SABnzbd back to Sonarr or Radarr when it's
// missing there: never added, because it was down while the apps were
// connected, or removed by hand. It's tried only while the client answers,
// at most every 10 minutes.
func (r *run) healClients(ctx context.Context, a api, app string, qbitOK bool, note func(string, string, bool)) {
	var list []provider
	if a.get(ctx, "/downloadclient", &list) != nil {
		return
	}
	cfg := arrs[app]
	for _, c := range []struct {
		id, impl string
		up       func() bool
		add      func() error
	}{
		{"qbittorrent", "QBittorrent", func() bool { return qbitOK }, func() error {
			return upsert(ctx, io.Discard, a, "/downloadclient", "QBittorrent", "qBittorrent", func(p provider) {
				r.qbitClient(p, cfg.field, r.cfg.Global[cfg.category])
			})
		}},
		{sabnzbd, "Sabnzbd", func() bool { return r.running(ctx, sabnzbd) && r.answers(ctx, sabnzbd) == nil }, func() error {
			return r.sabClient(ctx, io.Discard, a, cfg)
		}},
	} {
		if !r.enabled(c.id) || find(list, c.impl) != nil || !c.up() || !r.healed.due(app+"/addclient/"+c.id, clientEvery) {
			continue
		}
		if err := c.add(); err != nil {
			note(r.name(app), fmt.Sprintf("has no %s download client, and adding it back failed (%s); trying again in %s", r.name(c.id), reason(err), clientEvery), false)
		} else {
			note(r.name(app), fmt.Sprintf("had no %s download client, so dockarr added it back", r.name(c.id)), true)
		}
	}
}

// retest tests, once per interval, each provider that a health message names
// and want accepts. It reports whether it tested any.
func (r *run) retest(ctx context.Context, a api, app, kind, msg string, every time.Duration, want func(provider) bool, note func(string, string, bool)) bool {
	var list []provider
	if a.get(ctx, "/"+kind, &list) != nil {
		return false
	}
	tested := false
	for _, p := range list {
		name := str(p["name"])
		if name == "" || !strings.Contains(msg, name) || !want(p) || !r.healed.due(app+"/"+kind+"/"+name, every) {
			continue
		}
		tested = true
		err := a.do(ctx, http.MethodPost, "/"+kind+"/test", jsonBody(p), "application/json", nil)
		if err != nil {
			note(r.name(app), fmt.Sprintf("%s is still failing (%s); trying again in %s", name, reason(err), every), false)
		} else {
			note(r.name(app), name+" works again, so dockarr cleared the backoff it was on", true)
		}
	}
	return tested
}

// healTrackers re-tests Prowlarr's indexers that are on backoff, each at most
// every 6 hours, never one whose last test failed to sign in. It returns the
// ones still failing.
func (r *run) healTrackers(ctx context.Context, a api, note func(string, string, bool)) (map[int]bool, error) {
	var status []struct {
		IndexerID    int    `json:"indexerId"`
		DisabledTill string `json:"disabledTill"`
	}
	if err := a.get(ctx, "/indexerstatus", &status); err != nil {
		return nil, err
	}
	failing := map[int]bool{}
	for _, s := range status {
		if s.DisabledTill != "" {
			failing[s.IndexerID] = true
		}
	}
	h := &r.healed
	h.mu.Lock()
	for id := range h.login {
		if !failing[id] {
			delete(h.login, id) // it works again (e.g. you fixed its login): test it again if it fails
		}
	}
	h.mu.Unlock()
	for id := range failing {
		h.mu.Lock()
		_, badLogin := h.login[id]
		h.mu.Unlock()
		if badLogin || !h.due(fmt.Sprintf("prowlarr/%d", id), trackerEvery) {
			continue
		}
		var p provider
		if a.get(ctx, fmt.Sprintf("/indexer/%d", id), &p) != nil {
			continue
		}
		name := str(p["name"])
		err := testIndexer(ctx, a, p)
		if err == nil {
			delete(failing, id)
			note("Prowlarr", name+" works again, so dockarr cleared the backoff it was on", true)
			continue
		}
		why := reason(err)
		if loginTrouble.MatchString(why) {
			h.mu.Lock()
			if h.login == nil {
				h.login = map[int]string{}
			}
			h.login[id] = why
			h.mu.Unlock()
			note("Prowlarr", fmt.Sprintf("%s can't sign in: %s. dockarr stops testing it, since more failed logins could lock the account; check its login in Settings → Indexers.", name, why), false)
			continue
		}
		note("Prowlarr", fmt.Sprintf("%s is still failing (%s); trying again in %s", name, why, trackerEvery.Round(time.Hour)), false)
	}
	return failing, nil
}

// prowlarrIndexer returns the Prowlarr indexer ID a synced indexer points at
// (its base URL is http://prowlarr:9696/<id>/).
func prowlarrIndexer(p provider) (int, bool) {
	u := str(p.field("baseUrl"))
	_, rest, ok := strings.Cut(u, ":9696/")
	if !ok {
		return 0, false
	}
	var id int
	_, err := fmt.Sscanf(rest, "%d", &id)
	return id, err == nil
}

// reason is a short form of a failed test's error.
func reason(err error) string {
	var rj *Rejected
	var se *statusError
	switch {
	case errors.As(err, &rj):
		return strings.TrimSuffix(rj.Message, ".")
	case errors.As(err, &se):
		if m := firstMessage([]byte(se.body)); m != "" {
			return strings.TrimSuffix(m, ".")
		}
	}
	return err.Error()
}
