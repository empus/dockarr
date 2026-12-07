package wiring

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/empus/dockarr/internal/stack"
)

// seerrProfiles are the quality profiles Seerr requests with: Recyclarr's
// TRaSH profiles when they're there.
var seerrProfiles = map[string]string{"sonarr": "WEB-1080p", "radarr": "HD Bluray + WEB"}

type seerrArr struct {
	ID       int    `json:"id,omitempty"`
	Hostname string `json:"hostname"`
}

func (r *run) seerr() (api, error) {
	base, err := r.locate("seerr")
	return api{r.HTTP, base + "/api/v1", "X-Api-Key", r.cfg.Services["seerr"].Values["api_key"]}, err
}

// SetupSeerr signs Seerr in with the Plex account (its admin), connects it
// to the Plex server, turns on its TV and Movies libraries, adds Sonarr and
// Radarr, sets its public address and finishes its setup wizard. Each part
// is updated in place when it's run again.
func (w *Wirer) SetupSeerr(ctx context.Context, out io.Writer, folders Folders, publicURL string) error {
	r, err := w.start(ctx, folders)
	if err != nil {
		return err
	}
	a, err := r.seerr()
	if err != nil {
		return err
	}
	pms := r.plexServer()
	if pms == nil {
		return fmt.Errorf("set up Plex first (Setup → Plex)")
	}
	if err := r.ready(ctx, out, "Seerr", func() error { return a.get(ctx, "/settings/public", nil) }); err != nil {
		return err
	}
	if err := a.get(ctx, "/settings/main", nil); isStatus(err, http.StatusForbidden) {
		fmt.Fprintln(out, "  signing in with your Plex account, which becomes Seerr's admin")
		if err := a.send(ctx, http.MethodPost, "/auth/plex", map[string]string{"authToken": pms.Token}); err != nil {
			return fmt.Errorf("sign in with Plex: %w", err)
		}
	} else if err != nil {
		return err
	}
	port, _ := strconv.Atoi(r.plexPort())
	fmt.Fprintf(out, "  Plex server %s\n", pms.URL)
	if err := a.send(ctx, http.MethodPost, "/settings/plex", map[string]any{"ip": r.cfg.Global["plex_host"], "port": port, "useSsl": false}); err != nil {
		return fmt.Errorf("connect to Plex at %s: %w", pms.URL, err)
	}
	var libs []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Enabled bool   `json:"enabled"`
	}
	if err := a.post(ctx, "/settings/plex/library/sync", map[string]any{}, &libs); err != nil {
		return fmt.Errorf("read Plex's libraries: %w", err)
	}
	for _, l := range libs {
		if !l.Enabled {
			fmt.Fprintf(out, "  library %s\n", l.Name)
			if err := a.send(ctx, http.MethodPut, "/settings/plex/library/"+l.ID, map[string]bool{"enabled": true}); err != nil {
				return err
			}
		}
	}
	if len(libs) == 0 {
		return fmt.Errorf("Plex has no TV or Movies library yet")
	}
	a.send(ctx, http.MethodPost, "/settings/plex/sync", map[string]bool{"start": true})
	if err := r.seerrLinks(ctx, out, a, publicURL); err != nil {
		return err
	}
	return a.do(ctx, http.MethodPost, "/settings/initialize", nil, "", nil)
}

// seerrLinks adds or updates Sonarr and Radarr in Seerr, and sets the
// address its users open (when there is one).
func (r *run) seerrLinks(ctx context.Context, out io.Writer, a api, publicURL string) error {
	for _, id := range []string{"sonarr", "radarr"} {
		if r.enabled(id) {
			if err := r.seerrArr(ctx, out, a, id); err != nil {
				return fmt.Errorf("%s: %w", r.name(id), err)
			}
		}
	}
	if publicURL == "" {
		return nil
	}
	fmt.Fprintf(out, "  public address %s\n", publicURL)
	return a.send(ctx, http.MethodPost, "/settings/main", map[string]string{"applicationUrl": publicURL})
}

// wireSeerr keeps Seerr up to date once it's set up (Setup → Requests sets
// it up first, signing in with Plex): its Plex server, Sonarr and Radarr,
// and its address on the domain. It turns on no libraries, so ones the user
// turned off in Seerr stay off.
func (r *run) wireSeerr(ctx context.Context, out io.Writer) error {
	a, err := r.seerr()
	if err != nil {
		return err
	}
	var pub struct {
		Initialized bool `json:"initialized"`
	}
	if err := r.ready(ctx, out, "Seerr", func() error { return a.get(ctx, "/settings/public", &pub) }); err != nil {
		return err
	}
	if !pub.Initialized {
		fmt.Fprintln(out, "  not set up yet; Setup → Requests sets it up")
		return nil
	}
	var have struct {
		IP   string `json:"ip"`
		Port int    `json:"port"`
	}
	port, _ := strconv.Atoi(r.plexPort())
	if host := r.cfg.Global["plex_host"]; host != "" && a.get(ctx, "/settings/plex", &have) == nil && (have.IP != host || have.Port != port) {
		fmt.Fprintf(out, "  Plex server %s:%d\n", host, port)
		if err := a.send(ctx, http.MethodPost, "/settings/plex", map[string]any{"ip": host, "port": port, "useSsl": false}); err != nil {
			return fmt.Errorf("connect to Plex: %w", err)
		}
	}
	return r.seerrLinks(ctx, out, a, r.publicURL("seerr"))
}

// seerrArr adds or updates Sonarr or Radarr in Seerr, with dockarr's quality
// profile and library folder.
func (r *run) seerrArr(ctx context.Context, out io.Writer, a api, id string) error {
	mf, _ := r.Stack.Catalog().Get(id)
	conn := map[string]any{"hostname": id, "port": mf.WebPort, "apiKey": r.cfg.Services[id].Values["api_key"], "useSsl": false}
	var opts struct {
		Profiles []struct {
			ID   int
			Name string
		} `json:"profiles"`
		RootFolders []struct {
			ID   int
			Path string
		} `json:"rootFolders"`
	}
	if err := a.post(ctx, "/settings/"+id+"/test", conn, &opts); err != nil {
		return fmt.Errorf("Seerr can't reach it: %w", err)
	}
	if len(opts.Profiles) == 0 || len(opts.RootFolders) == 0 {
		return fmt.Errorf("it has no quality profile or library folder yet; run Setup → Apps first")
	}
	profile := opts.Profiles[0]
	for _, p := range opts.Profiles {
		if p.Name == seerrProfiles[id] {
			profile = p
		}
	}
	root := opts.RootFolders[0].Path
	want := r.share(ctx, arrs[id].root)
	if i := slices.IndexFunc(opts.RootFolders, func(f struct {
		ID   int
		Path string
	}) bool {
		return strings.TrimSuffix(f.Path, "/") == want
	}); i >= 0 {
		root = opts.RootFolders[i].Path
	}
	body := map[string]any{
		"name": mf.Name, "baseUrl": "", "activeProfileId": profile.ID, "activeProfileName": profile.Name,
		"activeDirectory": root, "is4k": false, "isDefault": true, "syncEnabled": true, "preventSearch": false,
		"tags": []int{}, "externalUrl": r.publicURL(id),
	}
	for k, v := range conn {
		body[k] = v
	}
	if id == "sonarr" {
		body["enableSeasonFolders"], body["seriesType"], body["animeSeriesType"], body["monitorNewItems"] = true, "standard", "anime", "all"
	} else {
		body["minimumAvailability"] = "released"
	}
	var have []seerrArr
	if err := a.get(ctx, "/settings/"+id, &have); err != nil {
		return err
	}
	fmt.Fprintf(out, "  %s with profile %s, library %s\n", mf.Name, profile.Name, root)
	if i := slices.IndexFunc(have, func(x seerrArr) bool { return x.Hostname == id }); i >= 0 {
		return a.send(ctx, http.MethodPut, fmt.Sprintf("/settings/%s/%d", id, have[i].ID), body)
	}
	return a.send(ctx, http.MethodPost, "/settings/"+id, body)
}

// publicURL is an app's https address on the domain, if it has one.
func (r *run) publicURL(id string) string {
	for _, rt := range stack.Routes(r.Stack.Catalog(), r.cfg, r.Stack.Paths()) {
		if rt.ID == id {
			return "https://" + rt.Host
		}
	}
	return ""
}

// CheckSeerr reports whether Seerr is set up and connected.
func (w *Wirer) CheckSeerr(ctx context.Context, folders Folders) Finding {
	f := Finding{ID: "seerr", Label: "Seerr", Status: Fail}
	r, err := w.start(ctx, folders)
	if err != nil {
		f.Detail = err.Error()
		return f
	}
	if !r.running(ctx, "seerr") {
		f.Detail = "not running. Set up Seerr starts it."
		return f
	}
	a, err := r.seerr()
	var pub struct {
		Initialized bool `json:"initialized"`
	}
	if err == nil {
		err = a.get(ctx, "/settings/public", &pub)
	}
	if err != nil {
		f.Detail = "its API doesn't answer: " + err.Error()
		return f
	}
	var c checker
	if !pub.Initialized {
		c.fail("not set up yet")
	}
	var plexCfg struct {
		IP        string `json:"ip"`
		Libraries []struct {
			Name    string `json:"name"`
			Enabled bool   `json:"enabled"`
		} `json:"libraries"`
	}
	switch err := a.get(ctx, "/settings/plex", &plexCfg); {
	case err != nil:
		c.fail("not signed in with Plex")
	case plexCfg.IP != r.cfg.Global["plex_host"]:
		c.fail("uses the Plex server at %q, not %s", plexCfg.IP, r.cfg.Global["plex_host"])
	default:
		var on []string
		for _, l := range plexCfg.Libraries {
			if l.Enabled {
				on = append(on, l.Name)
			}
		}
		c.good("Plex libraries " + strings.Join(on, ", "))
	}
	for _, id := range []string{"sonarr", "radarr"} {
		var have []seerrArr
		if !r.enabled(id) || a.get(ctx, "/settings/"+id, &have) != nil {
			continue
		}
		if slices.ContainsFunc(have, func(x seerrArr) bool { return x.Hostname == id }) {
			c.good(r.name(id))
		} else {
			c.fail("%s isn't added", r.name(id))
		}
	}
	f.Status, f.Detail = c.result()
	return f
}
