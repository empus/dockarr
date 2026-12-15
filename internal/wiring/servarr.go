package wiring

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/empus/dockarr/internal/stack"
)

// arr is how dockarr configures Sonarr or Radarr.
type arr struct {
	root     string // global setting of its library folder
	category string // global setting of its qBittorrent category
	field    string // download client field of the category
	rename   string // naming field that renames imported files
}

var arrs = map[string]arr{
	"sonarr": {"tv_dir", "tv_category", "tvCategory", "renameEpisodes"},
	"radarr": {"movies_dir", "movies_category", "movieCategory", "renameMovies"},
}

// client returns an API client for a Servarr app, with the key dockarr gave it.
func (r *run) client(id string) (api, error) {
	base, err := r.locate(id)
	if err != nil {
		return api{}, err
	}
	ver := "/api/v3"
	if id == "prowlarr" {
		ver = "/api/v1"
	}
	return api{r.HTTP, base + ver, "X-Api-Key", r.cfg.Services[id].Values["api_key"]}, nil
}

func (r *run) wireArr(ctx context.Context, out io.Writer, id string) error {
	a, err := r.client(id)
	if err != nil {
		return err
	}
	if err := r.ready(ctx, out, r.name(id), func() error { return a.get(ctx, "/system/status", nil) }); err != nil {
		return err
	}
	cfg := arrs[id]
	return errors.Join(
		r.login(ctx, out, a),
		r.rootFolder(ctx, out, a, r.share(ctx, cfg.root)),
		r.ifRunning(ctx, out, "qbittorrent", func() error {
			if err := r.clientUp(ctx, out, "qbittorrent"); err != nil {
				return fmt.Errorf("download client: %w", err)
			}
			err := upsert(ctx, out, a, "/downloadclient", "QBittorrent", "qBittorrent", func(p provider) {
				r.qbitClient(p, cfg.field, r.cfg.Global[cfg.category])
			})
			if err != nil {
				return fmt.Errorf("download client: %w", err)
			}
			return nil
		}),
		r.ifRunning(ctx, out, sabnzbd, func() error {
			if err := r.clientUp(ctx, out, sabnzbd); err != nil {
				return fmt.Errorf("download client SABnzbd: %w", err)
			}
			if err := r.sabClient(ctx, out, a, cfg); err != nil {
				return fmt.Errorf("download client SABnzbd: %w", err)
			}
			return nil
		}),
		r.wirePlex(ctx, out, a, id),
		r.mediaManagement(ctx, out, a),
		r.naming(ctx, out, a, id),
		refreshHealth(ctx, a),
	)
}

// refreshHealth asks the app to re-run its health checks now, so they
// reflect the new settings. It's only a refresh: failing to ask isn't an error.
func refreshHealth(ctx context.Context, a api) error {
	a.send(ctx, http.MethodPost, "/command", map[string]string{"name": "CheckHealth"})
	return nil
}

// ifRunning runs fn when the app it connects to is enabled and running;
// the app tests the connection when it saves it.
func (r *run) ifRunning(ctx context.Context, out io.Writer, id string, fn func() error) error {
	switch {
	case !r.enabled(id):
		return nil
	case !r.running(ctx, id):
		return fmt.Errorf("%s isn't running yet, so it can't be connected", r.name(id))
	}
	return fn()
}

// clientUp waits for a download client's web UI to answer before an app
// adds it: Sonarr and Radarr refuse a client they can't connect to, and
// wiring often runs just after the client was started or recreated.
func (r *run) clientUp(ctx context.Context, out io.Writer, id string) error {
	return r.ready(ctx, out, r.name(id), func() error { return r.answers(ctx, id) })
}

// answers reports whether an app's web UI answers at all: any response,
// even a login page or a 403, means it's up.
func (r *run) answers(ctx context.Context, id string) error {
	base, err := r.locate(id)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/", nil)
	if err != nil {
		return err
	}
	res, err := r.HTTP.Do(req)
	if err == nil {
		res.Body.Close()
	}
	return err
}

func (r *run) rootFolder(ctx context.Context, out io.Writer, a api, root string) error {
	var roots []struct{ Path string }
	if err := a.get(ctx, "/rootfolder", &roots); err != nil {
		return err
	}
	if hasRoot(roots, root) {
		return nil
	}
	fmt.Fprintf(out, "  adding root folder %s\n", root)
	if err := a.send(ctx, http.MethodPost, "/rootfolder", map[string]string{"path": root}); err != nil {
		return fmt.Errorf("add root folder %s (is the media share mounted?): %w", root, err)
	}
	return nil
}

func hasRoot(roots []struct{ Path string }, path string) bool {
	for _, x := range roots {
		if strings.TrimSuffix(x.Path, "/") == path {
			return true
		}
	}
	return false
}

// qbitClient points a download client at qBittorrent on the stack network.
func (r *run) qbitClient(p provider, field, category string) {
	u, _ := url.Parse(r.url("qbittorrent"))
	port, _ := strconv.Atoi(u.Port())
	p["enable"] = true
	p.set("host", u.Hostname())
	p.set("port", port)
	p.set("useSsl", false)
	p.set("urlBase", "")
	p.set("username", r.cfg.Global["app_username"])
	p.set("password", r.cfg.Global["app_password"])
	p.set(field, category)
}

// login sets the app's web UI login to the shared app login. Forms login
// and "required" are pinned by its environment.
func (r *run) login(ctx context.Context, out io.Writer, a api) error {
	var h map[string]any
	if err := a.get(ctx, "/config/host", &h); err != nil {
		return err
	}
	pw := r.cfg.Global["app_password"]
	h["authenticationMethod"], h["authenticationRequired"] = "forms", "enabled"
	h["username"], h["password"], h["passwordConfirmation"] = r.cfg.Global["app_username"], pw, pw
	fmt.Fprintf(out, "  login: %s\n", r.cfg.Global["app_username"])
	if err := a.send(ctx, http.MethodPut, fmt.Sprintf("/config/host/%v", h["id"]), h); err != nil {
		return fmt.Errorf("set login: %w", err)
	}
	return nil
}

// mediaManagement makes file handling safe for an existing library: a
// recycle bin instead of deleting, hardlinks instead of copies, and no
// permission changes or folder clean-ups.
func (r *run) mediaManagement(ctx context.Context, out io.Writer, a api) error {
	var mm map[string]any
	if err := a.get(ctx, "/config/mediamanagement", &mm); err != nil {
		return err
	}
	days, _ := strconv.Atoi(r.cfg.Global["recycle_days"])
	mm["recycleBin"], mm["recycleBinCleanupDays"] = r.share(ctx, "recycle_dir"), days
	mm["copyUsingHardlinks"], mm["setPermissionsLinux"], mm["deleteEmptyFolders"] = true, false, false
	fmt.Fprintf(out, "  recycle bin %s (emptied after %d days), hardlinks on, permissions left alone\n", mm["recycleBin"], days)
	if err := a.send(ctx, http.MethodPut, fmt.Sprintf("/config/mediamanagement/%v", mm["id"]), mm); err != nil {
		return fmt.Errorf("media management (is %s on the share?): %w", mm["recycleBin"], err)
	}
	return nil
}

// naming turns renaming of imported files on or off, as the app's Rename
// setting says (on by default). Files already in the library keep their
// names: the apps rename only what they import from now on.
func (r *run) naming(ctx context.Context, out io.Writer, a api, id string) error {
	field, want := arrs[id].rename, r.cfg.Services[id].Values["rename"] == "true"
	var n map[string]any
	if err := a.get(ctx, "/config/naming", &n); err != nil {
		return fmt.Errorf("naming: %w", err)
	}
	if n[field] != want {
		n[field] = want
		if err := a.send(ctx, http.MethodPut, fmt.Sprintf("/config/naming/%v", n["id"]), n); err != nil {
			return fmt.Errorf("naming: %w", err)
		}
	}
	fmt.Fprintf(out, "  renaming imported files %s\n", onOff(want))
	return nil
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func (r *run) checkArr(ctx context.Context, c *checker, id string) {
	a, err := r.client(id)
	if err == nil {
		err = a.get(ctx, "/system/status", nil)
	}
	if err != nil {
		c.fail("its API doesn't answer: %v", apiErr(err))
		return
	}
	r.checkLogin(ctx, c, a)
	cfg := arrs[id]
	root := r.share(ctx, cfg.root)
	var roots []struct {
		Path       string
		Accessible bool
	}
	switch err := a.get(ctx, "/rootfolder", &roots); {
	case err != nil:
		c.fail("root folders: %v", err)
	default:
		found := false
		for _, x := range roots {
			if strings.TrimSuffix(x.Path, "/") == root {
				found = true
				if x.Accessible {
					c.good("library " + root)
				} else {
					c.fail("it can't access its library %s", root)
				}
			}
		}
		if !found {
			c.fail("library %s isn't a root folder yet", root)
		}
	}
	if r.enabled("qbittorrent") {
		r.checkProvider(ctx, c, a, "/downloadclient", "QBittorrent", "qBittorrent", RepairQbitCategory, func(p provider) string {
			if want := r.cfg.Global[cfg.category]; p.field(cfg.field) != want {
				return fmt.Sprintf("category %v → %s", p.field(cfg.field), want)
			}
			return ""
		})
	}
	if r.enabled(sabnzbd) {
		r.checkProvider(ctx, c, a, "/downloadclient", "Sabnzbd", "SABnzbd", RepairSabCategory, func(p provider) string {
			if want := r.cfg.Global[cfg.category]; p.field(cfg.field) != want {
				return fmt.Sprintf("category %v → %s", p.field(cfg.field), want)
			}
			return ""
		})
	}
	r.checkPlex(ctx, c, a)
	var mm map[string]any
	if err := a.get(ctx, "/config/mediamanagement", &mm); err != nil {
		c.fail("media management: %v", err)
	} else if bin := r.share(ctx, "recycle_dir"); mm["recycleBin"] != bin {
		c.failFix(RepairRecycleBin, "recycle bin %v → %s", cmp.Or(fmt.Sprint(mm["recycleBin"]), "none"), bin)
	} else if mm["copyUsingHardlinks"] != true || mm["setPermissionsLinux"] != false || mm["deleteEmptyFolders"] != false {
		c.fail("file handling changed (hardlinks, permissions or empty folder clean-up)")
	} else {
		c.good("recycle bin " + bin)
	}
	var n map[string]any
	want := r.cfg.Services[id].Values["rename"] == "true"
	if err := a.get(ctx, "/config/naming", &n); err != nil {
		c.fail("naming: %v", err)
	} else if n[cfg.rename] != want {
		c.fail("renaming imported files is %s; its Rename setting says %s", onOff(n[cfg.rename] == true), onOff(want))
	} else {
		c.good("renaming " + onOff(want))
	}
	r.checkHealth(ctx, c, a)
}

// checkProvider checks the app's provider of an implementation: present,
// set up the way dockarr wants (bad returns what's off), and passing the
// app's own connection test.
// checkProvider checks the app's provider of an implementation; what bad
// reports about it can be put right alone by repair, if one is named.
func (r *run) checkProvider(ctx context.Context, c *checker, a api, path, impl, name, repair string, bad func(provider) string) {
	var list []provider
	if err := a.get(ctx, path, &list); err != nil {
		c.fail("%s: %v", name, err)
		return
	}
	p := find(list, impl)
	if p == nil {
		c.fail("%s isn't connected", name)
		return
	}
	if msg := bad(p); msg != "" {
		c.failFix(repair, "%s %s", name, msg)
		return
	}
	failed, err := testAll(ctx, a, path)
	switch id, _ := p["id"].(float64); {
	case err != nil:
		c.caution("%s: couldn't test the connection: %v", name, err)
	case failed[id] != "":
		c.fail("%s doesn't connect: %s", name, failed[id])
	default:
		c.good(name + " connected")
	}
}

// checkLogin tries the shared app login on the app's login form.
func (r *run) checkLogin(ctx context.Context, c *checker, a api) {
	base := a.base[:strings.LastIndex(a.base, "/api/")]
	form := url.Values{"username": {r.cfg.Global["app_username"]}, "password": {r.cfg.Global["app_password"]}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/login", strings.NewReader(form.Encode()))
	if err != nil {
		c.fail("login: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	hc := *r.HTTP
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := hc.Do(req)
	if err != nil {
		c.fail("login: %v", err)
		return
	}
	res.Body.Close()
	if res.StatusCode != http.StatusFound || strings.Contains(res.Header.Get("Location"), "loginFailed") {
		c.fail("the app login (%s) doesn't work", r.cfg.Global["app_username"])
		return
	}
	c.good("login " + r.cfg.Global["app_username"])
}

// checkHealth passes on the app's own health warnings, except Allowed Hosts
// (the apps are reached by IP and name on the LAN, so it stays unset) and
// indexer warnings, which the Indexers step covers.
func (r *run) checkHealth(ctx context.Context, c *checker, a api) {
	var issues []struct{ Source, Type, Message string }
	if a.get(ctx, "/health", &issues) != nil {
		return
	}
	for _, is := range issues {
		if is.Source != "AllowedHostsCheck" && !strings.HasPrefix(is.Source, "Indexer") {
			c.caution("%s", strings.TrimSuffix(is.Message, "."))
		}
	}
}

// apiErr explains a failed API call.
func apiErr(err error) error {
	if unauthorized(err) {
		return errors.New("it refused dockarr's API key; apply it again so it picks up its key")
	}
	return err
}

// wireProwlarr sets Prowlarr's login, syncs its indexers to Sonarr and
// Radarr, and routes tagged indexers through FlareSolverr.
func (r *run) wireProwlarr(ctx context.Context, out io.Writer) error {
	a, err := r.client("prowlarr")
	if err != nil {
		return err
	}
	if err := r.ready(ctx, out, "Prowlarr", func() error { return a.get(ctx, "/system/status", nil) }); err != nil {
		return err
	}
	prowlarr, _ := r.Stack.Catalog().Get("prowlarr")
	errs := []error{r.login(ctx, out, a)}
	for _, id := range []string{"sonarr", "radarr"} {
		if !r.enabled(id) {
			continue
		}
		mf, _ := r.Stack.Catalog().Get(id)
		err := upsert(ctx, out, a, "/applications", mf.Name, mf.Name, func(p provider) {
			p["syncLevel"] = "fullSync"
			p.set("prowlarrUrl", stack.InternalURL(prowlarr, r.cfg))
			p.set("baseUrl", stack.InternalURL(mf, r.cfg))
			p.set("apiKey", r.cfg.Services[id].Values["api_key"])
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("connect %s: %w", mf.Name, err))
		}
	}
	errs = append(errs, refreshHealth(ctx, a))
	return errors.Join(append(errs, r.ifRunning(ctx, out, "flaresolverr", func() error {
		tag, err := r.tag(ctx, a, "flaresolverr")
		if err != nil {
			return err
		}
		return upsert(ctx, out, a, "/indexerProxy", "FlareSolverr", "FlareSolverr", func(p provider) {
			p.set("host", "http://flaresolverr:8191/")
			tags, _ := p["tags"].([]any)
			for _, t := range tags {
				if t == float64(tag) {
					return
				}
			}
			p["tags"] = append(tags, tag)
		})
	}))...)
}

// tag returns the ID of a tag, creating it if missing.
func (r *run) tag(ctx context.Context, a api, label string) (int, error) {
	if id, err := r.tagID(ctx, a, label); err != nil || id > 0 {
		return id, err
	}
	var made struct {
		ID int `json:"id"`
	}
	if err := a.do(ctx, http.MethodPost, "/tag", jsonBody(map[string]string{"label": label}), "application/json", &made); err != nil {
		return 0, fmt.Errorf("add tag %s: %w", label, err)
	}
	return made.ID, nil
}

func (r *run) checkProwlarr(ctx context.Context, c *checker) {
	a, err := r.client("prowlarr")
	if err == nil {
		err = a.get(ctx, "/system/status", nil)
	}
	if err != nil {
		c.fail("its API doesn't answer: %v", apiErr(err))
		return
	}
	r.checkLogin(ctx, c, a)
	for _, id := range []string{"sonarr", "radarr"} {
		if !r.enabled(id) {
			continue
		}
		mf, _ := r.Stack.Catalog().Get(id)
		r.checkProvider(ctx, c, a, "/applications", mf.Name, mf.Name, "", func(p provider) string {
			if p.field("baseUrl") != stack.InternalURL(mf, r.cfg) {
				return fmt.Sprintf("points at %v", p.field("baseUrl"))
			}
			return ""
		})
	}
	if r.enabled("flaresolverr") {
		var list []provider
		if err := a.get(ctx, "/indexerProxy", &list); err != nil || find(list, "FlareSolverr") == nil {
			c.fail("FlareSolverr isn't set up as a proxy")
		} else {
			c.good("FlareSolverr for indexers tagged flaresolverr")
		}
	}
	r.checkHealth(ctx, c, a)
}
