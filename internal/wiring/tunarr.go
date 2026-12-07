package wiring

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/plex"
)

// Tunarr makes channels from the Plex libraries. dockarr adds the Plex
// server as its media source, has it read files straight from the share
// (mounted read-only) instead of streaming them from Plex, and adds a
// transcode profile a CPU without a GPU keeps up with. Channels are made in
// Tunarr itself.

// tunarrTranscode is the name of dockarr's transcode profile in Tunarr.
const tunarrTranscode = "720p for CPUs (dockarr)"

func (r *run) tunarr() (api, error) {
	base, err := r.locate("tunarr")
	return api{http: r.HTTP, base: base + "/api"}, err
}

func (r *run) wireTunarr(ctx context.Context, out io.Writer) error {
	a, err := r.tunarr()
	if err != nil {
		return err
	}
	if err := r.ready(ctx, out, "Tunarr", func() error { return a.get(ctx, "/version", nil) }); err != nil {
		return err
	}
	pms := r.plexServer()
	if pms == nil {
		fmt.Fprintln(out, "  Plex isn't set up yet; Settings → Live TV connects Tunarr to it once it is")
		return nil
	}
	err = r.tunarrSource(ctx, out, a, pms)
	if err == nil {
		err = r.tunarrLibraries(ctx, out, a, pms)
	}
	return errors.Join(err, tunarrDirect(ctx, out, a), tunarrProfile(ctx, out, a))
}

// tunarrPlex returns the ID of Tunarr's media source for the Plex server,
// or "" when it has none.
func tunarrPlex(ctx context.Context, a api, pms *plex.PMS) (string, error) {
	var sources []struct{ ID, Type, URI string }
	if err := a.get(ctx, "/media-sources", &sources); err != nil {
		return "", err
	}
	for _, s := range sources {
		if s.Type == "plex" && strings.TrimSuffix(s.URI, "/") == pms.URL {
			return s.ID, nil
		}
	}
	return "", nil
}

// tunarrSource adds the Plex server, with the paths where Tunarr finds its
// libraries' files on the share when Plex sees them elsewhere.
func (r *run) tunarrSource(ctx context.Context, out io.Writer, a api, pms *plex.PMS) error {
	if id, err := tunarrPlex(ctx, a, pms); err != nil || id != "" {
		return err
	}
	id, err := pms.Identity(ctx)
	if err != nil {
		return fmt.Errorf("Plex at %s: %w", pms.URL, err)
	}
	sections, err := pms.Sections(ctx)
	if err != nil {
		return fmt.Errorf("Plex at %s: %w", pms.URL, err)
	}
	type replacement struct {
		ServerPath string `json:"serverPath"`
		LocalPath  string `json:"localPath"`
	}
	paths := []replacement{}
	for _, k := range []struct{ kind, dir string }{{"show", "tv_dir"}, {"movie", "movies_dir"}} {
		if from, to := plexMap(sections, k.kind, r.share(ctx, k.dir)); from != "" {
			paths = append(paths, replacement{ServerPath: to, LocalPath: from})
			fmt.Fprintf(out, "  Plex's %s is %s here\n", to, from)
		}
	}
	fmt.Fprintf(out, "  adding Plex at %s as a media source\n", pms.URL)
	return a.send(ctx, http.MethodPost, "/media-sources", map[string]any{
		"type": "plex", "name": "Plex", "uri": pms.URL, "accessToken": pms.Token, "clientIdentifier": id.MachineIdentifier,
		"userId": nil, "username": nil, "pathReplacements": paths, "sendGuideUpdates": false,
	})
}

// tunarrLibrary is one of a media source's libraries in Tunarr. Its
// externalKey is the Plex library's key.
type tunarrLibrary struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Key     string `json:"externalKey"`
	Enabled bool   `json:"enabled"`
}

func tunarrLibraries(ctx context.Context, a api, source string) ([]tunarrLibrary, error) {
	var libs []tunarrLibrary
	err := a.get(ctx, "/media-sources/"+url.PathEscape(source)+"/libraries", &libs)
	return libs, err
}

// tunarrLibraries turns on, in Tunarr, the Plex libraries in the share's TV
// and Movies folders, which Tunarr then scans. Tunarr adds a source's
// libraries turned off; once any is on, the choice is left to the user.
func (r *run) tunarrLibraries(ctx context.Context, out io.Writer, a api, pms *plex.PMS) error {
	source, err := tunarrPlex(ctx, a, pms)
	if err != nil || source == "" {
		return err
	}
	libs, err := tunarrLibraries(ctx, a, source)
	if err != nil || slices.ContainsFunc(libs, func(l tunarrLibrary) bool { return l.Enabled }) {
		return err
	}
	sections, err := pms.Sections(ctx)
	if err != nil {
		return fmt.Errorf("Plex at %s: %w", pms.URL, err)
	}
	keys := r.shareSections(ctx, sections)
	on := 0
	for _, l := range libs {
		if !slices.Contains(keys, l.Key) {
			continue
		}
		fmt.Fprintf(out, "  turning on Plex's %s library (Tunarr scans it now)\n", l.Name)
		if err := a.send(ctx, http.MethodPut, "/media-sources/"+url.PathEscape(source)+"/libraries/"+url.PathEscape(l.ID), map[string]bool{"enabled": true}); err != nil {
			return fmt.Errorf("turn on %s: %w", l.Name, err)
		}
		on++
	}
	if on == 0 {
		fmt.Fprintln(out, "  none of Plex's libraries are in the share's TV or Movies folder; turn on the ones to use in Tunarr")
	}
	return nil
}

// shareSections returns the keys of Plex's libraries in the share's TV and
// Movies folders, as Plex sees them.
func (r *run) shareSections(ctx context.Context, sections []plex.Section) []string {
	var keys []string
	for _, k := range []struct{ kind, dir string }{{"show", "tv_dir"}, {"movie", "movies_dir"}} {
		root := r.share(ctx, k.dir)
		if _, to := plexMap(sections, k.kind, root); to != "" {
			root = strings.TrimSuffix(to, "/")
		}
		for _, s := range sections {
			if s.Type == k.kind && slices.ContainsFunc(s.Locations, func(l plex.Location) bool { return strings.TrimSuffix(l.Path, "/") == root }) {
				keys = append(keys, s.Key)
			}
		}
	}
	return keys
}

// tunarrDirect has Tunarr read files from the share, not stream them from Plex.
func tunarrDirect(ctx context.Context, out io.Writer, a api) error {
	var s map[string]any
	if err := a.get(ctx, "/plex-settings", &s); err != nil {
		return err
	}
	if s["streamPath"] == "direct" {
		return nil
	}
	fmt.Fprintln(out, "  reading files straight from the share")
	s["streamPath"] = "direct"
	return a.send(ctx, http.MethodPut, "/plex-settings", s)
}

// tunarrProfile adds dockarr's 720p H.264 transcode profile, made from
// Tunarr's default, and makes it the default for new channels. Channels
// that already exist keep theirs.
func tunarrProfile(ctx context.Context, out io.Writer, a api) error {
	var configs []map[string]any
	if err := a.get(ctx, "/transcode_configs", &configs); err != nil {
		return err
	}
	var base map[string]any
	for _, c := range configs {
		if c["name"] == tunarrTranscode {
			return nil
		}
		if base == nil || c["isDefault"] == true {
			base = c
		}
	}
	if base == nil {
		return errors.New("Tunarr has no transcode profile to start from")
	}
	delete(base, "id")
	base["name"] = tunarrTranscode
	base["isDefault"] = true
	base["hardwareAccelerationMode"] = "none"
	base["resolution"] = map[string]int{"widthPx": 1280, "heightPx": 720}
	base["videoFormat"] = "h264"
	base["videoPreset"] = "veryfast"
	base["videoBitRate"] = 3000
	base["videoBufferSize"] = 6000
	fmt.Fprintf(out, "  adding the transcode profile %q, the default for new channels\n", tunarrTranscode)
	return a.send(ctx, http.MethodPost, "/transcode_configs", base)
}

// checkTunarr reports Tunarr's Plex source and channels.
func (r *run) checkTunarr(ctx context.Context, c *checker) {
	a, err := r.tunarr()
	if err != nil {
		c.fail("%v", err)
		return
	}
	if pms := r.plexServer(); pms != nil {
		source, err := tunarrPlex(ctx, a, pms)
		switch {
		case err != nil:
			c.fail("its API doesn't answer: %v", err)
			return
		case source == "":
			c.fail("doesn't have your Plex server yet")
		default:
			libs, err := tunarrLibraries(ctx, a, source)
			var names []string
			for _, l := range libs {
				if l.Enabled {
					names = append(names, l.Name)
				}
			}
			switch {
			case err != nil:
				c.fail("list its Plex libraries: %v", err)
			case len(names) == 0:
				c.caution("none of your Plex libraries are on; Deploy and connect turns on TV and Movies")
			default:
				c.good("reads Plex's " + strings.Join(names, ", "))
			}
		}
	}
	n, err := tunarrChannels(ctx, a)
	if err != nil {
		c.fail("list its channels: %v", err)
		return
	}
	if n == 0 {
		c.caution("no channels yet: open Tunarr to make one from your shows or movies, then register it in Plex again")
		return
	}
	c.good(plural(n, "channel"))
}

// tunarrChannels counts Tunarr's channels.
func tunarrChannels(ctx context.Context, a api) (int, error) {
	var channels []struct{ Number int }
	err := a.get(ctx, "/channels", &channels)
	return len(channels), err
}

// tunarrEmpty reports whether Tunarr has no channels. Its tuner then offers
// Plex a placeholder, channel 1 "Tunarr", which leads to its setup page and
// has no guide; it isn't a channel to turn on.
func (r *run) tunarrEmpty(ctx context.Context) bool {
	a, err := r.tunarr()
	if err != nil {
		return false
	}
	n, err := tunarrChannels(ctx, a)
	return err == nil && n == 0
}

func plural(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}
