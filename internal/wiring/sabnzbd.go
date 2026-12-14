package wiring

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/empus/dockarr/internal/stack"
)

const sabnzbd = "sabnzbd"

// sabAPI calls SABnzbd's API, which takes everything as query parameters.
type sabAPI struct {
	http      *http.Client
	base, key string
}

func (s sabAPI) call(ctx context.Context, q url.Values, out any) error {
	q.Set("apikey", s.key)
	q.Set("output", "json")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/api?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	res, err := s.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the URL holds the API key
		}
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	var e struct {
		Error string `json:"error"`
	}
	switch {
	case res.StatusCode/100 != 2:
		return &statusError{res.StatusCode, strings.TrimSpace(string(raw))}
	case json.Unmarshal(raw, &e) == nil && e.Error != "":
		return fmt.Errorf("SABnzbd: %s", e.Error)
	case out == nil:
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (s sabAPI) set(ctx context.Context, section string, kv ...string) error {
	q := url.Values{"mode": {"set_config"}, "section": {section}}
	for i := 0; i+1 < len(kv); i += 2 {
		q.Set(kv[i], kv[i+1])
	}
	return s.call(ctx, q, nil)
}

// sabKey reads the API key SABnzbd writes to its config on its first start.
func (r *run) sabKey() (string, error) {
	raw, err := os.ReadFile(filepath.Join(r.Stack.Paths().AppData, sabnzbd, "sabnzbd.ini"))
	if err != nil {
		return "", fmt.Errorf("SABnzbd hasn't written its config yet: %w", err)
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok && strings.TrimSpace(k) == "api_key" {
			return strings.TrimSpace(v), nil
		}
	}
	return "", fmt.Errorf("no api_key in SABnzbd's config")
}

func (r *run) sab(ctx context.Context, out io.Writer) (sabAPI, error) {
	base, err := r.locate(sabnzbd)
	if err != nil {
		return sabAPI{}, err
	}
	s := sabAPI{http: r.HTTP, base: base}
	err = r.ready(ctx, out, "SABnzbd", func() error {
		if s.key, err = r.sabKey(); err != nil {
			return err
		}
		return s.call(ctx, url.Values{"mode": {"version"}}, nil)
	})
	return s, err
}

// wireSab sets SABnzbd's folders, categories and Usenet server. Downloads in
// progress go to the scratch disk, finished ones to the share's Usenet
// folder, in a folder per category.
func (r *run) wireSab(ctx context.Context, out io.Writer) error {
	s, err := r.sab(ctx, out)
	if err != nil {
		return err
	}
	done := r.share(ctx, "usenet_dir")
	fmt.Fprintf(out, "  downloads in %s, finished in %s\n", sabIncomplete, done)
	if err := s.set(ctx, "misc", "keyword", "download_dir", "value", sabIncomplete); err != nil {
		return err
	}
	if err := s.set(ctx, "misc", "keyword", "complete_dir", "value", done); err != nil {
		return err
	}
	// SABnzbd answers OK but keeps its old folders when it won't change
	// them, so they're read back. The rest is set up either way.
	var cfg sabConfig
	if err := s.call(ctx, url.Values{"mode": {"get_config"}, "section": {"misc"}}, &cfg); err != nil {
		return fmt.Errorf("read back SABnzbd's folders: %w", err)
	}
	dirsErr := sabDirs(ctx, s, cfg.Config.Misc, done)
	for _, k := range []string{"tv_category", "movies_category"} {
		cat := r.cfg.Global[k]
		if err := s.set(ctx, "categories", "name", cat, "dir", cat); err != nil {
			return fmt.Errorf("category %s: %w", cat, err)
		}
	}
	if err := r.sabNames(ctx, out, s); err != nil {
		return err
	}
	v := r.cfg.Services[sabnzbd].Values
	if v["server_host"] == "" {
		fmt.Fprintln(out, "  no Usenet server yet; enter yours in Settings → Usenet")
		return dirsErr
	}
	fmt.Fprintf(out, "  Usenet server %s:%s, %s connections, SSL\n", v["server_host"], v["server_port"], v["server_connections"])
	return errors.Join(dirsErr, s.set(ctx, "servers", "name", v["server_host"], "displayname", v["server_host"], "host", v["server_host"],
		"port", v["server_port"], "username", v["server_username"], "password", v["server_password"],
		"connections", v["server_connections"], "ssl", "1", "enable", "1"))
}

// sabBusy counts the jobs that stop SABnzbd changing its download folder:
// downloads in its queue, and finished ones still being checked, repaired,
// unpacked or moved.
func sabBusy(ctx context.Context, s sabAPI) (int, error) {
	var q struct {
		Queue struct {
			Total json.Number `json:"noofslots_total"`
		} `json:"queue"`
	}
	if err := s.call(ctx, url.Values{"mode": {"queue"}, "limit": {"1"}}, &q); err != nil {
		return 0, err
	}
	var h struct {
		History struct {
			Slots []struct {
				Status string `json:"status"`
			} `json:"slots"`
		} `json:"history"`
	}
	if err := s.call(ctx, url.Values{"mode": {"history"}, "limit": {"20"}}, &h); err != nil {
		return 0, err
	}
	n, _ := q.Queue.Total.Int64()
	for _, j := range h.History.Slots {
		if j.Status != "Completed" && j.Status != "Failed" {
			n++
		}
	}
	return int(n), nil
}

// sabDirs is dirs' error, saying when SABnzbd's jobs are why it kept its
// old download folder.
func sabDirs(ctx context.Context, s sabAPI, m sabMisc, done string) error {
	err := m.dirs(done)
	if err == nil || m.DownloadDir == sabIncomplete {
		return err
	}
	if n, berr := sabBusy(ctx, s); berr == nil && n > 0 {
		jobs := "1 job"
		if n > 1 {
			jobs = fmt.Sprintf("%d jobs", n)
		}
		return fmt.Errorf("downloads in progress still go to %s, not %s on the scratch disk: SABnzbd changes that folder only when nothing is queued or being unpacked, and it has %s. dockarr's self-heal moves it once they've finished; until then SABnzbd downloads as before", cmp.Or(m.DownloadDir, "its default"), sabIncomplete, jobs)
	}
	return err
}

// SABnzbd answers only to names in its host_whitelist (unless it has a web
// login), to stop DNS rebinding. Its names on the domain, which Traefik
// passes on, are added to it; names already there are kept.

// sabHosts are SABnzbd's names on the domain, e.g. sabnzbd.example.com.
func (r *run) sabHosts() []string {
	var out []string
	for _, rt := range stack.Routes(r.Stack.Catalog(), r.cfg, r.Stack.Paths()) {
		if rt.ID == sabnzbd {
			out = append(out, rt.Host)
		}
	}
	return out
}

// sabWhitelist reads SABnzbd's host_whitelist.
func sabWhitelist(ctx context.Context, s sabAPI) ([]string, error) {
	var cfg struct {
		Config struct {
			Misc struct {
				HostWhitelist []string `json:"host_whitelist"`
			} `json:"misc"`
		} `json:"config"`
	}
	q := url.Values{"mode": {"get_config"}, "section": {"misc"}, "keyword": {"host_whitelist"}}
	if err := s.call(ctx, q, &cfg); err != nil {
		return nil, fmt.Errorf("read SABnzbd's allowed names: %w", err)
	}
	return cfg.Config.Misc.HostWhitelist, nil
}

// missingNames returns the hosts not in list, whatever their case.
func missingNames(list, hosts []string) []string {
	var out []string
	for _, h := range hosts {
		if !slices.ContainsFunc(list, func(n string) bool { return strings.EqualFold(strings.TrimSpace(n), h) }) {
			out = append(out, h)
		}
	}
	return out
}

// sabNames lets SABnzbd answer at its names on the domain.
func (r *run) sabNames(ctx context.Context, out io.Writer, s sabAPI) error {
	list, err := sabWhitelist(ctx, s)
	if err != nil {
		return err
	}
	add := missingNames(list, r.sabHosts())
	if len(add) == 0 {
		return nil
	}
	fmt.Fprintf(out, "  answering at %s\n", strings.Join(add, ", "))
	return s.set(ctx, "misc", "keyword", "host_whitelist", "value", strings.Join(append(list, add...), ", "))
}

// sabClient points a Sonarr or Radarr download client at SABnzbd.
func (r *run) sabClient(ctx context.Context, out io.Writer, a api, cfg arr) error {
	key, err := r.sabKey()
	if err != nil {
		return err
	}
	u, _ := url.Parse(r.url(sabnzbd))
	port, _ := strconv.Atoi(u.Port())
	return upsert(ctx, out, a, "/downloadclient", "Sabnzbd", "SABnzbd", func(p provider) {
		p["enable"] = true
		p.set("host", u.Hostname())
		p.set("port", port)
		p.set("useSsl", false)
		p.set("urlBase", "")
		p.set("apiKey", key)
		p.set(cfg.field, r.cfg.Global[cfg.category])
	})
}

// CheckSab reports whether SABnzbd answers and has a Usenet server.
func (w *Wirer) CheckSab(ctx context.Context, folders Folders) Finding {
	f := Finding{ID: sabnzbd, Label: "SABnzbd", Status: Fail}
	r, err := w.start(ctx, folders)
	if err != nil {
		f.Detail = err.Error()
		return f
	}
	if !r.running(ctx, sabnzbd) {
		f.Detail = "not running. Deploy and connect starts it."
		return f
	}
	base, err := r.locate(sabnzbd)
	key, kerr := r.sabKey()
	if err != nil || kerr != nil {
		f.Detail = errors.Join(err, kerr).Error()
		return f
	}
	var cfg sabConfig
	if err := (sabAPI{r.HTTP, base, key}).call(ctx, url.Values{"mode": {"get_config"}}, &cfg); err != nil {
		f.Detail = "its API doesn't answer: " + err.Error()
		return f
	}
	var c checker
	if done := r.share(ctx, "usenet_dir"); cfg.Config.Misc.dirs(done) != nil {
		c.fail("%v", sabDirs(ctx, sabAPI{r.HTTP, base, key}, cfg.Config.Misc, done))
	} else {
		c.good("downloads in " + sabIncomplete + ", finished in " + done)
	}
	switch list, err := sabWhitelist(ctx, sabAPI{r.HTTP, base, key}); {
	case err != nil:
		c.fail("%v", err)
	case len(missingNames(list, r.sabHosts())) > 0:
		c.fail("refuses its names %s (not in its allowed host names)", strings.Join(missingNames(list, r.sabHosts()), ", "))
	case len(r.sabHosts()) > 0:
		c.good("answers at " + strings.Join(r.sabHosts(), ", "))
	}
	host := r.cfg.Services[sabnzbd].Values["server_host"]
	switch {
	case host == "":
		c.fail("enter your Usenet server above")
	case !hasSabServer(cfg.Config.Servers, host):
		c.fail("Usenet server %s isn't added yet", host)
	default:
		c.good("Usenet server " + host)
	}
	f.Status, f.Detail = c.result()
	return f
}

// sabIncomplete is where SABnzbd keeps downloads in progress: usenet/ on the
// scratch disk, which the Usenet step creates.
const sabIncomplete = "/scratch/usenet"

type sabConfig struct {
	Config struct {
		Misc    sabMisc     `json:"misc"`
		Servers []sabServer `json:"servers"`
	} `json:"config"`
}

type sabMisc struct {
	DownloadDir  string `json:"download_dir"`
	CompleteDir  string `json:"complete_dir"`
	DownloadFree string `json:"download_free"` // pause when less is free, e.g. "500M"
}

// dirs says what's wrong with SABnzbd's folders, or nil.
func (m sabMisc) dirs(done string) error {
	if m.DownloadDir != sabIncomplete {
		return fmt.Errorf("downloads in progress go to %s, not %s on the scratch disk (SABnzbd keeps its old folder when it can't write the new one: the Scratch disk step's Prepare folder creates it, and its checks test it)", cmp.Or(m.DownloadDir, "its default"), sabIncomplete)
	}
	if m.CompleteDir != done {
		return fmt.Errorf("finished downloads go to %s, not %s", m.CompleteDir, done)
	}
	return nil
}

type sabServer struct {
	Host   string `json:"host"`
	Enable int    `json:"enable"`
}

func hasSabServer(list []sabServer, host string) bool {
	for _, s := range list {
		if s.Host == host && s.Enable == 1 {
			return true
		}
	}
	return false
}
