package wiring

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Indexers are added in Prowlarr, which syncs them to Sonarr and Radarr.
// dockarr offers Prowlarr's own definitions (private and public torrent
// trackers, and Usenet indexers such as NZBgeek), plus a custom Newznab or Torznab
// indexer for any other site, by its address and API key. It shows the
// fields each one needs; credentials go straight to Prowlarr and are never
// stored by dockarr.

// IndexerDef is one indexer Prowlarr knows.
type IndexerDef struct {
	ID          string `json:"id" doc:"Definition to pass when adding it"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Language    string `json:"language"`
	Protocol    string `json:"protocol" enum:"torrent,usenet"`
	Custom      bool   `json:"custom" doc:"Any other site, added by its address and API key"`
	Public      bool   `json:"public" doc:"A public torrent tracker: no account, more fakes and malware"`
}

// Indexer is one indexer in Prowlarr.
type Indexer struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	Protocol     string `json:"protocol" enum:"torrent,usenet"`
	Enabled      bool   `json:"enabled"`
	Priority     int    `json:"priority" doc:"1 is highest; Sonarr and Radarr prefer higher-priority indexers"`
	Flaresolverr bool   `json:"flaresolverr" doc:"Goes through FlareSolverr"`
	Problem      string `json:"problem,omitempty" doc:"Prowlarr's last error, while it's backing off"`
	Host         string `json:"host,omitempty" doc:"The site's host name, e.g. torrentleech.org"`
}

// Rejected is a request the user can fix: bad values, or Prowlarr refusing
// the indexer (wrong login, site unreachable).
type Rejected struct{ Message string }

func (e *Rejected) Error() string { return e.Message }

// feeds are Prowlarr's API-based indexers. Prowlarr lists each site it
// knows (NZBgeek, Anthelion…) as its own entry of one of these, all with
// the same definition name, plus a generic one with no address, which
// dockarr offers as the custom indexer.
var feeds = map[string]string{"Newznab": "usenet", "Torznab": "torrent"}

const (
	idKey         = "_dockarr_id"     // a definition's ID when Prowlarr's isn't unique; removed before saving
	customKey     = "_dockarr_custom" // the custom indexer; removed before saving
	nameField     = "_name"           // the form field that names the indexer
	priorityField = "_priority"       // the form field for the indexer's priority
)

// schemaCache holds Prowlarr's definitions (6 MB) for an hour.
type schemaCache struct {
	mu   sync.Mutex
	at   time.Time
	defs []provider
}

// slowAPI is Prowlarr's API with time for it to test a site, which it does
// when an indexer is added or tested (up to 100 seconds by default).
func (r *run) slowAPI() (api, error) {
	a, err := r.client("prowlarr")
	if err != nil {
		return api{}, err
	}
	hc := *r.HTTP
	hc.Timeout = 2 * time.Minute
	a.http = &hc
	return a, nil
}

func (w *Wirer) definitions(ctx context.Context, a api) ([]provider, error) {
	w.schema.mu.Lock()
	defer w.schema.mu.Unlock()
	if w.schema.defs != nil && time.Since(w.schema.at) < time.Hour {
		return w.schema.defs, nil
	}
	var all []provider
	if err := a.get(ctx, "/indexer/schema", &all); err != nil {
		return nil, fmt.Errorf("read Prowlarr's indexer list: %w", err)
	}
	defs := []provider{}
	for _, p := range all {
		impl := str(p["implementation"])
		switch {
		case feeds[impl] != "":
			defs = append(defs, feed(p, impl))
		case impl == "Torrent RSS Feed":
		case str(p["protocol"]) == "usenet", p["privacy"] == "private", p["privacy"] == "public":
			defs = append(defs, p)
		}
	}
	slices.SortFunc(defs, func(a, b provider) int {
		return strings.Compare(strings.ToLower(str(a["name"])), strings.ToLower(str(b["name"])))
	})
	w.schema.defs, w.schema.at = defs, time.Now()
	return defs, nil
}

// feed gives a Newznab or Torznab entry its own ID. The one without an
// address becomes the custom indexer; a known site whose description is
// only the protocol's gets its address instead.
func feed(p provider, impl string) provider {
	addr := str(p.field("baseUrl"))
	switch {
	case addr == "":
		p[idKey], p[customKey] = "custom:"+feeds[impl], true
		p["name"] = "Custom " + impl + " indexer"
		p["description"] = "Any other site that offers a " + impl + " API: enter its name, address and your API key"
	default:
		p[idKey] = impl + ":" + str(p["name"])
		if d := str(p["description"]); strings.Contains(d, "Newznab is an API") || strings.Contains(d, "Newznab-like api") {
			p["description"] = impl + " API at " + strings.TrimPrefix(strings.TrimPrefix(addr, "https://"), "http://")
		}
	}
	return p
}

func defID(p provider) string {
	for _, k := range []string{idKey, "definitionName"} {
		if id := str(p[k]); id != "" {
			return id
		}
	}
	return str(p["implementation"])
}

func def(p provider) IndexerDef {
	return IndexerDef{ID: defID(p), Name: str(p["name"]), Description: str(p["description"]), Language: str(p["language"]),
		Protocol: protocol(p), Custom: p[customKey] == true, Public: public(p)}
}

// priority reads an indexer's priority, as Prowlarr sent it (a JSON
// number) or as dockarr set it.
func priority(p provider) int { return intValue(p["priority"]) }

// intValue reads a number as JSON gave it (a float64) or as dockarr set it.
func intValue(v any) int {
	if n, ok := v.(int); ok {
		return n
	}
	return int(num(v))
}

// public reports whether an indexer is a public torrent tracker.
func public(p provider) bool { return protocol(p) == "torrent" && p["privacy"] == "public" }

func protocol(p provider) string {
	if str(p["protocol"]) == "usenet" {
		return "usenet"
	}
	return "torrent"
}

// prowlarr starts a pass for an indexer request.
func (w *Wirer) prowlarr(ctx context.Context) (*run, api, error) {
	r, err := w.start(ctx, nil)
	if err != nil {
		return nil, api{}, err
	}
	if !r.enabled("prowlarr") || !r.running(ctx, "prowlarr") {
		return nil, api{}, &Rejected{"Prowlarr isn't running. Deploy it in the Apps step first."}
	}
	a, err := r.slowAPI()
	return r, a, err
}

// IndexerDefs lists the indexers Prowlarr can add: private and public
// trackers, and Usenet indexers.
func (w *Wirer) IndexerDefs(ctx context.Context) ([]IndexerDef, error) {
	_, a, err := w.prowlarr(ctx)
	if err != nil {
		return nil, err
	}
	defs, err := w.definitions(ctx, a)
	if err != nil {
		return nil, err
	}
	out := make([]IndexerDef, len(defs))
	for i, p := range defs {
		out[i] = def(p)
	}
	return out, nil
}

// IndexerForm returns the fields one tracker needs: its usual settings,
// without Prowlarr's advanced ones.
func (w *Wirer) IndexerForm(ctx context.Context, id string) (IndexerForm, error) {
	_, a, err := w.prowlarr(ctx)
	if err != nil {
		return IndexerForm{}, err
	}
	p, err := w.find(ctx, a, id)
	if err != nil {
		return IndexerForm{}, err
	}
	return form(p), nil
}

func (w *Wirer) find(ctx context.Context, a api, id string) (provider, error) {
	defs, err := w.definitions(ctx, a)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(defs, func(p provider) bool { return defID(p) == id })
	if i < 0 {
		return nil, &Rejected{"Prowlarr has no indexer " + id}
	}
	// A deep copy, so filling it in doesn't change the cache.
	b, _ := json.Marshal(defs[i])
	var p provider
	return p, json.Unmarshal(b, &p)
}

// AddIndexer adds a tracker or Usenet indexer to Prowlarr with the given
// field values.
// Prowlarr signs in to test it before saving. If Cloudflare blocks the
// site, it's tagged to go through FlareSolverr and tried again.
func (w *Wirer) AddIndexer(ctx context.Context, id string, values map[string]any) (Indexer, error) {
	r, a, err := w.prowlarr(ctx)
	if err != nil {
		return Indexer{}, err
	}
	p, err := w.find(ctx, a, id)
	if err != nil {
		return Indexer{}, err
	}
	if err := apply(p, values, false); err != nil {
		return Indexer{}, err
	}
	delete(p, idKey)
	delete(p, customKey)
	var profiles []struct{ ID int }
	if err := a.get(ctx, "/appprofile", &profiles); err != nil || len(profiles) == 0 {
		return Indexer{}, errors.Join(errors.New("Prowlarr has no sync profile"), err)
	}
	p["enable"], p["appProfileId"] = true, profiles[0].ID
	// FlareSolverr only when the site turns out to need it: it's slow.
	flare := false
	for {
		if flare {
			tag, err := r.tag(ctx, a, "flaresolverr")
			if err != nil {
				return Indexer{}, err
			}
			p["tags"] = []int{tag}
		}
		var saved struct{ ID int }
		start := time.Now()
		err := a.do(ctx, http.MethodPost, "/indexer", jsonBody(p), "application/json", &saved)
		var se *statusError
		switch {
		case err == nil:
			ix := Indexer{ID: saved.ID, Name: str(p["name"]), Protocol: protocol(p), Enabled: true, Priority: priority(p), Flaresolverr: flare}
			return ix, r.syncIndexers(ctx, a)
		case !flare && r.enabled("flaresolverr") && strings.Contains(strings.ToLower(err.Error()), "cloudflare"):
			flare = true // try again through FlareSolverr
		case errors.As(err, &se) && se.code == http.StatusBadRequest:
			return Indexer{}, &Rejected{"Prowlarr couldn't add it: " + siteError(se.body) + siteAnswer(ctx, a, start)}
		default:
			return Indexer{}, err
		}
	}
}

// Indexers lists Prowlarr's indexers.
func (w *Wirer) Indexers(ctx context.Context) ([]Indexer, error) {
	r, a, err := w.prowlarr(ctx)
	if err != nil {
		return nil, err
	}
	return r.indexers(ctx, a)
}

func (r *run) indexers(ctx context.Context, a api) ([]Indexer, error) {
	var list []provider
	var status []struct {
		IndexerID         int    `json:"indexerId"`
		DisabledTill      string `json:"disabledTill"`
		MostRecentFailure string `json:"mostRecentFailure"`
	}
	if err := errors.Join(a.get(ctx, "/indexer", &list), a.get(ctx, "/indexerstatus", &status)); err != nil {
		return nil, err
	}
	tag, _ := r.tagID(ctx, a, "flaresolverr")
	out := []Indexer{}
	for _, p := range list {
		ix := Indexer{ID: int(num(p["id"])), Name: str(p["name"]), Protocol: protocol(p), Enabled: p["enable"] == true, Priority: priority(p), Host: siteHost(p)}
		tags, _ := p["tags"].([]any)
		ix.Flaresolverr = tag > 0 && slices.Contains(tags, any(float64(tag)))
		for _, s := range status {
			if s.IndexerID == ix.ID && s.DisabledTill != "" {
				ix.Problem = "failing; Prowlarr retries after " + s.DisabledTill
			}
		}
		out = append(out, ix)
	}
	return out, nil
}

// TestIndexer has Prowlarr test one indexer now.
func (w *Wirer) TestIndexer(ctx context.Context, id int) error {
	_, a, err := w.prowlarr(ctx)
	if err != nil {
		return err
	}
	var p provider
	if err := a.get(ctx, fmt.Sprintf("/indexer/%d", id), &p); err != nil {
		return err
	}
	return testIndexer(ctx, a, p)
}

// testIndexer has Prowlarr test an indexer; a failure is Rejected with the
// site's own words where Prowlarr logged them.
func testIndexer(ctx context.Context, a api, p provider) error {
	start := time.Now()
	err := a.do(ctx, http.MethodPost, "/indexer/test", jsonBody(p), "application/json", nil)
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusBadRequest {
		return &Rejected{siteError(se.body) + siteAnswer(ctx, a, start)}
	}
	return err
}

// SyncIndexers asks Prowlarr to push its indexers to the apps now.
func (w *Wirer) SyncIndexers(ctx context.Context) error {
	r, a, err := w.prowlarr(ctx)
	if err != nil {
		return err
	}
	return r.syncIndexers(ctx, a)
}

// syncIndexers has Prowlarr push its indexers to Sonarr and Radarr and waits
// for it to finish, then has those apps re-run their health checks, so their
// "no indexers" warnings clear and the checks that follow see the result.
func (r *run) syncIndexers(ctx context.Context, a api) error {
	if err := r.command(ctx, a, "ApplicationIndexerSync"); err != nil {
		return fmt.Errorf("sync indexers to Sonarr and Radarr: %w", err)
	}
	for _, id := range []string{"sonarr", "radarr"} {
		if app, err := r.client(id); err == nil && r.enabled(id) {
			r.command(ctx, app, "CheckHealth") // only a refresh
		}
	}
	return nil
}

// command runs a Servarr command and waits up to a minute for it to finish.
func (r *run) command(ctx context.Context, a api, name string) error {
	var cmd struct {
		ID     int    `json:"id"`
		Status string `json:"status"`
	}
	if err := a.do(ctx, http.MethodPost, "/command", jsonBody(map[string]string{"name": name}), "application/json", &cmd); err != nil {
		return err
	}
	for deadline := time.Now().Add(time.Minute); ; {
		switch cmd.Status {
		case "completed":
			return nil
		case "failed", "aborted", "cancelled", "orphaned":
			return fmt.Errorf("%s %s", name, cmd.Status)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s didn't finish within a minute", name)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(r.Wait / 4):
		}
		if err := a.get(ctx, fmt.Sprintf("/command/%d", cmd.ID), &cmd); err != nil {
			return err
		}
	}
}

// tagID returns a tag's ID, or 0 if it doesn't exist.
func (r *run) tagID(ctx context.Context, a api, label string) (int, error) {
	var tags []struct {
		ID    int    `json:"id"`
		Label string `json:"label"`
	}
	if err := a.get(ctx, "/tag", &tags); err != nil {
		return 0, err
	}
	for _, t := range tags {
		if t.Label == label {
			return t.ID, nil
		}
	}
	return 0, nil
}

// siteHost is the host name of an indexer's address, without "www.".
func siteHost(p provider) string {
	addr := str(p.field("baseUrl"))
	if u := urls(p); addr == "" && len(u) > 0 {
		addr = str(u[0])
	}
	u, err := url.Parse(addr)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

func str(v any) string { s, _ := v.(string); return s }

func jsonBody(v any) *bytes.Reader {
	b, _ := json.Marshal(v)
	return bytes.NewReader(b)
}
