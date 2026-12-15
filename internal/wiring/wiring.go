package wiring

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/progress"
	"github.com/empus/dockarr/internal/safehttp"
	"github.com/empus/dockarr/internal/stack"
)

// Apps are the apps dockarr configures, in the order it does so: Prowlarr
// and Bazarr connect to Sonarr and Radarr.
var Apps = []string{"sonarr", "radarr", "prowlarr", "bazarr"}

// Helpers run beside the apps: FlareSolverr and Unpackerr need no setup;
// qbit_manage, Cleanuparr and Recyclarr are configured by Wire.
var Helpers = []string{"flaresolverr", "unpackerr", "qbit_manage", "cleanuparr", "recyclarr"}

// wireOrder is the order Wire configures in: SABnzbd first (Sonarr and
// Radarr test its categories), then the apps, then the helpers that connect
// to them, then Seerr (once it's set up), which requests from Sonarr and
// Radarr.
var wireOrder = append(append([]string{sabnzbd}, Apps...), "qbit_manage", "cleanuparr", "recyclarr", "seerr")

// Touches reports whether applying these services (none means all) can
// change how the apps are connected.
func Touches(ids []string) bool {
	return len(ids) == 0 || slices.ContainsFunc(ids, func(id string) bool {
		return slices.Contains(wireOrder, id) || slices.Contains(LiveTV, id) || id == "qbittorrent" || id == "flaresolverr"
	})
}

// Check outcomes, as in the setup wizard.
const (
	OK   = "ok"
	Warn = "warn"
	Fail = "fail"
)

// Finding is the result of checking one app's wiring. Fix names the Setup
// action that fixes it, when it's not the step's main one.
type Finding struct {
	ID, Label, Status, Detail, Fix string
	Problems                       []Problem // each thing that's wrong
}

// Folders returns the share's existing folder for a configured relative
// path (matched in any case), so the apps use e.g. an existing TV/.
type Folders func(ctx context.Context, rel string) string

// Wirer configures and checks the apps.
type Wirer struct {
	Stack  *stack.Manager
	Docker host.Docker
	HTTP   *http.Client
	// HostAddr is where published ports are reached when dockarr isn't on
	// the stack network.
	HostAddr  string
	schema    schemaCache
	onNetwork atomic.Bool // joined the stack network once; it stays joined
	healed    healState   // what the self-heal job last tested (heal.go)
	// dispatcharrToken is Dispatcharr's access token, reused while it works.
	dispatcharrToken tokenCache
	// guideMisses are new channels the self-heal job found no guide for.
	guideMisses missCache
	// Ready is how long to wait for an app's API after it starts; Wait is
	// the pause between tries. Shortened in tests.
	Ready, Wait time.Duration
}

// New returns a Wirer for the stack.
func New(stk *stack.Manager, d host.Docker) *Wirer {
	return &Wirer{Stack: stk, Docker: d, HTTP: safehttp.Client(30 * time.Second),
		HostAddr: HostAddr(), Ready: 2 * time.Minute, Wait: 2 * time.Second}
}

// run is one wiring or checking pass.
type run struct {
	*Wirer
	cfg     *stack.Config
	joined  bool
	folders Folders
}

func (w *Wirer) start(ctx context.Context, folders Folders) (*run, error) {
	cfg, err := w.Stack.Config(ctx)
	if err != nil {
		return nil, err
	}
	if !w.onNetwork.Load() && Join(ctx, w.Docker) {
		w.onNetwork.Store(true)
	}
	return &run{w, cfg, w.onNetwork.Load(), folders}, nil
}

func (r *run) via() string {
	if r.joined {
		return "over the stack network"
	}
	return "through their published ports on " + r.HostAddr
}

func (r *run) enabled(id string) bool {
	sc := r.cfg.Services[id]
	return sc != nil && sc.Enabled
}

func (r *run) name(id string) string {
	if mf, ok := r.Stack.Catalog().Get(id); ok {
		return mf.Name
	}
	return id
}

func (r *run) running(ctx context.Context, id string) bool {
	out, err := r.Docker.Run(ctx, nil, "inspect", "-f", "{{.State.Status}}", r.Stack.Container(id))
	return err == nil && strings.TrimSpace(out) == "running"
}

// share is a configured folder's path as the apps see it.
func (r *run) share(ctx context.Context, key string) string {
	return "/data/" + r.folders(ctx, r.cfg.Global[key])
}

// Wire configures every enabled, running app and connects it to the others.
// It reports each app's progress to out and returns what failed.
func (w *Wirer) Wire(ctx context.Context, out io.Writer, folders Folders) error {
	r, err := w.start(ctx, folders)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "› Connecting the apps (dockarr reaches them %s)\n", r.via())
	var errs []error
	for _, id := range append(slices.Clone(wireOrder), liveOrder...) {
		if !r.enabled(id) {
			continue
		}
		if !r.running(ctx, id) {
			fmt.Fprintf(out, "%s isn't running; skipped\n", r.name(id))
			continue
		}
		fmt.Fprintf(out, "› %s\n", r.name(id))
		stop := progress.Still(out, func(d time.Duration) string { return fmt.Sprintf("  … still working on %s (%s)", r.name(id), d) })
		err := r.wireOne(ctx, out, id)
		stop()
		if err != nil {
			fmt.Fprintf(out, "  ✗ %v\n", err)
			errs = append(errs, fmt.Errorf("%s: %w", r.name(id), err))
		}
	}
	return errors.Join(errs...)
}

func (r *run) wireOne(ctx context.Context, out io.Writer, id string) error {
	switch id {
	case sabnzbd:
		return r.wireSab(ctx, out)
	case "prowlarr":
		return r.wireProwlarr(ctx, out)
	case "bazarr":
		return r.wireBazarr(ctx, out)
	case "qbit_manage":
		return r.wireQbitManage(ctx, out)
	case "cleanuparr":
		return r.wireCleanuparr(ctx, out)
	case "recyclarr":
		return r.syncRecyclarr(ctx, out)
	case "seerr":
		return r.wireSeerr(ctx, out)
	case "tunarr":
		return r.wireTunarr(ctx, out)
	case "dispatcharr":
		return r.wireDispatcharr(ctx, out)
	}
	return r.wireArr(ctx, out, id)
}

// Check reports, for each enabled app, whether it's configured and
// connected the way Wire leaves it.
func (w *Wirer) Check(ctx context.Context, folders Folders) []Finding {
	r, err := w.start(ctx, folders)
	if err != nil {
		return []Finding{{ID: "config", Label: "Stack settings", Status: Fail, Detail: err.Error()}}
	}
	out := []Finding{{ID: "reach", Label: "dockarr reaches the apps", Status: OK, Detail: r.via()}}
	for _, id := range Apps {
		if !r.enabled(id) {
			continue
		}
		f := Finding{ID: id, Label: r.name(id), Status: Fail}
		if !r.running(ctx, id) {
			f.Detail = "not running. Deploy and connect starts it."
			out = append(out, f)
			continue
		}
		var c checker
		switch id {
		case "prowlarr":
			r.checkProwlarr(ctx, &c)
		case "bazarr":
			r.checkBazarr(ctx, &c)
		default:
			r.checkArr(ctx, &c, id)
		}
		f.Status, f.Detail = c.result()
		f.Problems = c.bad
		out = append(out, f)
		if (id == "sonarr" || id == "radarr") && r.profileName(id) != "" {
			out = append(out, r.checkQuality(ctx, id))
		}
	}
	for _, id := range Helpers {
		if r.enabled(id) {
			f := Finding{ID: id, Label: r.name(id), Status: OK, Detail: "running"}
			if !r.running(ctx, id) {
				f.Status, f.Detail = Fail, "not running. Deploy and connect starts it."
			}
			out = append(out, f)
		}
	}
	return out
}

// checker collects what's right and wrong with one app.
type checker struct {
	ok, warn []string
	bad      []Problem
}

func (c *checker) good(s string)                { c.ok = append(c.ok, s) }
func (c *checker) fail(format string, a ...any) { c.failFix("", format, a...) }

// failFix is a problem that a repair puts right on its own.
func (c *checker) failFix(repair, format string, a ...any) {
	c.bad = append(c.bad, Problem{Text: fmt.Sprintf(format, a...), Repair: repair})
}
func (c *checker) caution(format string, a ...any) {
	c.warn = append(c.warn, fmt.Sprintf(format, a...))
}

// result is the overall status, and a detail with what works on its first
// line and each problem on a line of its own.
func (c *checker) result() (status, detail string) {
	lines := []string{strings.Join(c.ok, " · ")}
	for _, p := range c.bad {
		lines = append(lines, p.Text)
	}
	lines = append(lines, c.warn...)
	if lines[0] == "" {
		lines = lines[1:]
	}
	switch {
	case len(c.bad) > 0:
		status = Fail
	case len(c.warn) > 0:
		status = Warn
	default:
		status = OK
	}
	return status, strings.Join(lines, "\n")
}

// ready waits for an app's API to answer, while it starts.
func (r *run) ready(ctx context.Context, out io.Writer, name string, call func() error) error {
	deadline := time.Now().Add(r.Ready)
	said := false
	for {
		err := call()
		switch {
		case err == nil:
			return nil
		case unauthorized(err):
			return fmt.Errorf("%s refused dockarr's API key; apply it again so it picks up its key", name)
		case time.Now().After(deadline):
			return fmt.Errorf("%s's API didn't answer within %s: %w", name, r.Ready, err)
		}
		if !said {
			fmt.Fprintf(out, "  waiting for %s to start\n", name)
			said = true
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(r.Wait):
		}
	}
}

// provider is a Servarr provider (download client, application, indexer
// proxy) kept as raw JSON, so fields dockarr doesn't manage are sent back
// unchanged.
type provider map[string]any

func (p provider) fields() []any { f, _ := p["fields"].([]any); return f }

func (p provider) field(name string) any {
	for _, f := range p.fields() {
		if m, ok := f.(map[string]any); ok && m["name"] == name {
			return m["value"]
		}
	}
	return nil
}

func (p provider) set(name string, v any) {
	for _, f := range p.fields() {
		if m, ok := f.(map[string]any); ok && m["name"] == name {
			m["value"] = v
			return
		}
	}
	p["fields"] = append(p.fields(), map[string]any{"name": name, "value": v})
}

// find returns the first provider of an implementation.
func find(list []provider, impl string) provider {
	i := slices.IndexFunc(list, func(p provider) bool { return p["implementation"] == impl })
	if i < 0 {
		return nil
	}
	return list[i]
}

// upsert updates the app's provider of an implementation, or creates it from
// the schema, named name. dockarr's values are set by edit; anything else
// keeps its current value.
func upsert(ctx context.Context, out io.Writer, a api, path, impl, name string, edit func(provider)) error {
	var list []provider
	if err := a.get(ctx, path, &list); err != nil {
		return err
	}
	p, method, url := find(list, impl), http.MethodPut, ""
	if p != nil {
		url = fmt.Sprintf("%s/%v", path, p["id"])
		fmt.Fprintf(out, "  updating %s\n", p["name"])
	} else {
		var schema []provider
		if err := a.get(ctx, path+"/schema", &schema); err != nil {
			return err
		}
		if p = find(schema, impl); p == nil {
			return fmt.Errorf("this version has no %s %s", impl, path)
		}
		p["name"], method, url = name, http.MethodPost, path
		fmt.Fprintf(out, "  adding %s\n", name)
	}
	edit(p)
	// forceSave saves despite warnings, but an app still refuses a provider
	// it can't connect to. That's usually the other app restarting, so the
	// save is tried again for a while.
	for try := 1; ; try++ {
		err := a.send(ctx, method, url+"?forceSave=true", p)
		if err == nil || !cantReach(err) || try == reachTries {
			return err
		}
		fmt.Fprintf(out, "  it can't reach %s yet (%s); trying again in %s\n", name, reason(err), reachWait)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(reachWait):
		}
	}
}

// reachTries and reachWait are how often, and how far apart, a provider
// save that the app refused with "Unable to connect" is tried.
var (
	reachTries = 4
	reachWait  = 10 * time.Second
)

// cantReach reports an app refusing to save a provider because it couldn't
// connect to it ("Unable to connect to qBittorrent").
func cantReach(err error) bool {
	var se *statusError
	return errors.As(err, &se) && se.code == http.StatusBadRequest && strings.Contains(strings.ToLower(se.body), "unable to connect")
}

// testAll runs an app's own connection test of its providers and returns
// the failures, keyed by provider ID.
func testAll(ctx context.Context, a api, path string) (map[float64]string, error) {
	var res []struct {
		ID       float64 `json:"id"`
		IsValid  bool    `json:"isValid"`
		Failures []struct {
			ErrorMessage string `json:"errorMessage"`
		} `json:"validationFailures"`
	}
	if err := a.do(ctx, http.MethodPost, path+"/testall", nil, "", &res); err != nil {
		return nil, err
	}
	bad := map[float64]string{}
	for _, t := range res {
		if !t.IsValid {
			msg := "test failed"
			if len(t.Failures) > 0 {
				msg = t.Failures[0].ErrorMessage
			}
			bad[t.ID] = msg
		}
	}
	return bad, nil
}
