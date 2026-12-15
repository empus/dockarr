package wiring

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net"
	"path"
	"strconv"
	"strings"

	"github.com/empus/dockarr/internal/plex"
)

// plexKind is the Plex library type each app fills.
var plexKind = map[string]string{"sonarr": "show", "radarr": "movie"}

// plexEvents are the Sonarr and Radarr events that make Plex rescan; each
// app has only some of them.
var plexEvents = []string{"onDownload", "onUpgrade", "onImportComplete", "onRename",
	"onSeriesDelete", "onEpisodeFileDelete", "onEpisodeFileDeleteForUpgrade",
	"onMovieDelete", "onMovieFileDelete", "onMovieFileDeleteForUpgrade"}

// plexServer is the Plex server picked in Settings → Plex, or nil before then.
func (r *run) plexServer() *plex.PMS {
	h, tok := r.cfg.Global["plex_host"], r.cfg.Global["plex_token"]
	if h == "" || tok == "" {
		return nil
	}
	return &plex.PMS{HTTP: r.HTTP, URL: "http://" + net.JoinHostPort(h, r.plexPort()), Token: tok}
}

func (r *run) plexPort() string { return cmp.Or(r.cfg.Global["plex_port"], "32400") }

// plexMap returns how Plex sees an app's library folder, when it differs (a
// Plex server outside the stack mounts the share elsewhere): the location
// of a library of the right kind whose folder has the same name, or the only
// location of the only such library. Empty when the paths are the same.
func plexMap(sections []plex.Section, kind, root string) (from, to string) {
	var named, all []string
	for _, s := range sections {
		if s.Type != kind {
			continue
		}
		for _, l := range s.Locations {
			p := strings.TrimSuffix(l.Path, "/")
			if p == root {
				return "", ""
			}
			all = append(all, p)
			if strings.EqualFold(path.Base(p), path.Base(root)) {
				named = append(named, p)
			}
		}
	}
	switch {
	case len(named) == 1:
		return root + "/", named[0] + "/"
	case len(all) == 1:
		return root + "/", all[0] + "/"
	}
	return "", ""
}

// wirePlex tells Sonarr or Radarr to have Plex rescan what it imports.
func (r *run) wirePlex(ctx context.Context, out io.Writer, a api, id string) error {
	pms := r.plexServer()
	if pms == nil {
		return nil
	}
	sections, err := pms.Sections(ctx)
	if err != nil {
		return fmt.Errorf("Plex at %s: %w", pms.URL, err)
	}
	kind := plexKind[id]
	if !hasSection(sections, kind) {
		return fmt.Errorf("Plex has no %s library yet; add one in Plex (Settings → Plex creates it for a Plex server in the stack)", map[string]string{"show": "TV", "movie": "Movies"}[kind])
	}
	from, to := plexMap(sections, kind, r.share(ctx, arrs[id].root))
	if from != "" {
		fmt.Fprintf(out, "  Plex sees %s as %s\n", from, to)
	}
	port, _ := strconv.Atoi(r.plexPort())
	err = upsert(ctx, out, a, "/notification", "PlexServer", "Plex", func(p provider) {
		p.set("host", r.cfg.Global["plex_host"])
		p.set("port", port)
		p.set("useSsl", false)
		p.set("authToken", pms.Token)
		p.set("updateLibrary", true)
		p.set("mapFrom", from)
		p.set("mapTo", to)
		for _, ev := range plexEvents {
			if _, ok := p[ev]; ok {
				p[ev] = true
			}
		}
	})
	if err != nil {
		return fmt.Errorf("Plex connection: %w", err)
	}
	return nil
}

func hasSection(sections []plex.Section, kind string) bool {
	for _, s := range sections {
		if s.Type == kind {
			return true
		}
	}
	return false
}

func (r *run) checkPlex(ctx context.Context, c *checker, a api) {
	if r.plexServer() == nil {
		return
	}
	r.checkProvider(ctx, c, a, "/notification", "PlexServer", "Plex", "", func(p provider) string {
		if p.field("host") != r.cfg.Global["plex_host"] {
			return fmt.Sprintf("points at %v, not %s", p.field("host"), r.cfg.Global["plex_host"])
		}
		return ""
	})
}
