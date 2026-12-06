package wiring

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Indexers are added in Prowlarr, which syncs them to Sonarr and Radarr.
// dockarr offers Prowlarr's own definitions of private trackers and shows
// the fields each one needs; credentials go straight to Prowlarr and are
// never stored by dockarr.

// IndexerDef is one tracker Prowlarr knows.
type IndexerDef struct {
	ID          string `json:"id" doc:"Definition to pass when adding it"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Language    string `json:"language"`
}

// Indexer is one indexer in Prowlarr.
type Indexer struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	Enabled      bool   `json:"enabled"`
	Flaresolverr bool   `json:"flaresolverr" doc:"Goes through FlareSolverr"`
	Problem      string `json:"problem,omitempty" doc:"Prowlarr's last error, while it's backing off"`
}

// Rejected is a request the user can fix: bad values, or Prowlarr refusing
// the indexer (wrong login, site unreachable).
type Rejected struct{ Message string }

func (e *Rejected) Error() string { return e.Message }

// Prowlarr's generic indexers need a feed URL rather than a login; they're
// not trackers to pick from a list.
var generic = []string{"Newznab", "Torznab", "Torrent RSS Feed"}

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
	defs := all[:0]
	for _, p := range all {
		if p["privacy"] == "private" && !slices.Contains(generic, str(p["implementation"])) {
			defs = append(defs, p)
		}
	}
	slices.SortFunc(defs, func(a, b provider) int {
		return strings.Compare(strings.ToLower(str(a["name"])), strings.ToLower(str(b["name"])))
	})
	w.schema.defs, w.schema.at = defs, time.Now()
	return defs, nil
}

func defID(p provider) string {
	if id := str(p["definitionName"]); id != "" {
		return id
	}
	return str(p["implementation"])
}

func def(p provider) IndexerDef {
	return IndexerDef{ID: defID(p), Name: str(p["name"]), Description: str(p["description"]), Language: str(p["language"])}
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

// IndexerDefs lists the private trackers Prowlarr can add.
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
		return nil, &Rejected{"Prowlarr has no private indexer " + id}
	}
	// A deep copy, so filling it in doesn't change the cache.
	b, _ := json.Marshal(defs[i])
	var p provider
	return p, json.Unmarshal(b, &p)
}

// AddIndexer adds a private tracker to Prowlarr with the given field values.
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
	f := form(p)
	if f.Unsupported != "" {
		return Indexer{}, &Rejected{f.Unsupported}
	}
	for name, v := range values {
		i := slices.IndexFunc(f.Fields, func(fd IndexerField) bool { return fd.Name == name && fd.Type != "info" })
		if i < 0 {
			return Indexer{}, &Rejected{"unknown field " + name}
		}
		if err := f.Fields[i].set(v); err != nil {
			return Indexer{}, err
		}
	}
	var profiles []struct{ ID int }
	if err := a.get(ctx, "/appprofile", &profiles); err != nil || len(profiles) == 0 {
		return Indexer{}, errors.Join(errors.New("Prowlarr has no sync profile"), err)
	}
	p["enable"], p["appProfileId"] = true, profiles[0].ID
	if p["priority"] == nil {
		p["priority"] = 25
	}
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
			ix := Indexer{ID: saved.ID, Name: str(p["name"]), Enabled: true, Flaresolverr: flare}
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
		ix := Indexer{ID: int(num(p["id"])), Name: str(p["name"]), Enabled: p["enable"] == true}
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

// CheckIndexers reports Prowlarr's indexers, whether Prowlarr has seen them
// failing, and whether Sonarr and Radarr received them.
func (w *Wirer) CheckIndexers(ctx context.Context) []Finding {
	ix := Finding{ID: "indexers", Label: "Private indexers in Prowlarr", Status: Fail}
	r, a, err := w.prowlarr(ctx)
	if err != nil {
		ix.Detail = err.Error()
		return []Finding{ix}
	}
	list, err := r.indexers(ctx, a)
	if err != nil {
		ix.Detail = err.Error()
		return []Finding{ix}
	}
	// Prowlarr's own failure tracking, not a fresh test: testing signs in to
	// every tracker, and private trackers don't like needless requests.
	var c checker
	var names []string
	for _, i := range list {
		switch {
		case !i.Enabled:
			c.caution("%s is turned off", i.Name)
		case i.Problem != "":
			c.fail("%s is %s. Test it to see why.", i.Name, i.Problem)
		default:
			names = append(names, i.Name)
		}
	}
	if len(list) == 0 {
		c.fail("none yet. Add one below.")
	} else if len(names) > 0 {
		c.good(strings.Join(names, ", ") + " working")
	}
	ix.Status, ix.Detail = c.result()
	out := []Finding{ix}
	for _, id := range []string{"sonarr", "radarr"} {
		if !r.enabled(id) || len(names) == 0 {
			continue
		}
		f := Finding{ID: "sync-" + id, Label: r.name(id) + " has them"}
		app, err := r.client(id)
		var got []provider
		if err == nil {
			err = app.get(ctx, "/indexer", &got)
		}
		switch {
		case err != nil:
			f.Status, f.Detail = Fail, err.Error()
		case len(got) == 0:
			f.Status, f.Detail = Warn, "not yet. Prowlarr syncs only indexers with "+map[string]string{"sonarr": "TV", "radarr": "movie"}[id]+" categories; Sync now pushes them."
		default:
			f.Status, f.Detail = OK, fmt.Sprintf("%d from Prowlarr", len(got))
		}
		out = append(out, f)
	}
	return out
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

// siteError keeps the site's own words from Prowlarr's message, e.g.
// "Unable to connect to indexer, check the log … Error: Invalid login!".
func siteError(msg string) string {
	if i := strings.LastIndex(msg, "Error:"); i >= 0 && strings.TrimSpace(msg[i+6:]) != "" {
		return strings.TrimSpace(msg[i+6:])
	}
	return msg
}

// siteAnswer returns what the site replied to a failed test, which Prowlarr
// logs but leaves out of its API error (e.g. only "Forbidden"), as
// ` The site said: "…"`, or "" if it didn't log one. Prowlarr writes its log
// just after it answers, so this waits up to 3 seconds for the entry.
func siteAnswer(ctx context.Context, a api, since time.Time) string {
	for range 10 {
		if said := loggedReply(ctx, a, since); said != "" {
			return ` The site said: "` + said + `"`
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(300 * time.Millisecond):
		}
	}
	return ""
}

// loggedReply is the body of the newest "HTTP Error" warning Prowlarr logged
// since a time, made readable.
func loggedReply(ctx context.Context, a api, since time.Time) string {
	var res struct {
		Records []struct {
			Time    time.Time `json:"time"`
			Message string    `json:"message"`
		} `json:"records"`
	}
	if a.get(ctx, "/log?page=1&pageSize=20&sortKey=time&sortDirection=descending&level=warn", &res) != nil {
		return ""
	}
	for _, rec := range res.Records {
		if rec.Time.Before(since.Add(-2 * time.Second)) {
			break
		}
		// "HTTP Error - Res: HTTP/2.0 [GET] <url>: 403.Forbidden (38 bytes)\n<body>"
		head, body, ok := strings.Cut(rec.Message, "\n")
		if ok && strings.HasPrefix(head, "HTTP Error - Res:") {
			return tidyBody(body)
		}
	}
	return ""
}

// tidyBody makes a response body readable: a JSON error's message, or the
// text of an HTML page, shortened.
func tidyBody(body string) string {
	var j map[string]any
	if json.Unmarshal([]byte(body), &j) == nil {
		for _, k := range []string{"error", "message", "msg"} {
			if s := str(j[k]); s != "" {
				return s
			}
		}
	}
	t := strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(body, " "))), " ")
	if len(t) > 200 {
		t = t[:200] + "…"
	}
	return t
}

func str(v any) string { s, _ := v.(string); return s }

func jsonBody(v any) *bytes.Reader {
	b, _ := json.Marshal(v)
	return bytes.NewReader(b)
}
