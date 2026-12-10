package wiring

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/plex"
)

// A film or show that's already on disk when Seerr sends it to Radarr or
// Sonarr is found by the app, not imported, so the app never tells Plex to
// scan for it. Seerr then shows it as processing for good, since Plex
// doesn't have it. The self-heal job finds approved requests in that state
// and has Plex scan their folder; Seerr's next Plex sync marks them
// available.

const (
	scanEvery = 5 * time.Minute // how often requests are checked
	scanAgain = 6 * time.Hour   // how soon the same folder may be scanned again
)

// scanWaiting has Plex scan the folders of approved requests that Sonarr or
// Radarr already has files for.
func (r *run) scanWaiting(ctx context.Context, note func(app, msg string, ok bool)) {
	pms := r.plexServer()
	if pms == nil || !r.enabled("seerr") || !r.running(ctx, "seerr") || !r.healed.due("plexscan", scanEvery) {
		return
	}
	seerr, err := r.seerr()
	if err != nil {
		return
	}
	var reqs struct {
		Results []struct {
			Media struct {
				MediaType string `json:"mediaType"`
				TmdbID    int    `json:"tmdbId"`
				TvdbID    int    `json:"tvdbId"`
				Status    int
			}
		}
	}
	if seerr.get(ctx, "/request?filter=processing&take=50&sort=added", &reqs) != nil {
		return
	}
	var sections []plex.Section
	for _, q := range reqs.Results {
		m := q.Media
		if m.Status != 3 { // processing: approved, not in Plex
			continue
		}
		title, folder, kind, ok := r.onDisk(ctx, m.MediaType, m.TmdbID, m.TvdbID)
		if !ok || !r.healed.due("plexscan/"+folder, scanAgain) {
			continue
		}
		if sections == nil {
			if sections, err = pms.Sections(ctx); err != nil {
				return // Plex is busy; the next round tries again
			}
		}
		section, where, found := plexFolder(sections, kind, folder)
		if !found {
			continue
		}
		app := map[string]string{"movie": "Radarr", "show": "Sonarr"}[kind]
		if err := pms.ScanFolder(ctx, section, where); err != nil {
			note("Plex", fmt.Sprintf("couldn't scan %s for %s: %v", where, title, err), false)
			continue
		}
		note("Plex", fmt.Sprintf("scanned the folder of %s: %s had it on disk, but Plex didn't show it yet", title, app), true)
	}
}

// onDisk is the folder of a requested film or show that Radarr or Sonarr
// has files for, with its title and Plex library type.
func (r *run) onDisk(ctx context.Context, mediaType string, tmdb, tvdb int) (title, folder, kind string, ok bool) {
	var app, query string
	switch {
	case mediaType == "movie" && tmdb > 0:
		app, kind, query = "radarr", "movie", "/movie?tmdbId="+fmt.Sprint(tmdb)
	case mediaType == "tv" && tvdb > 0:
		app, kind, query = "sonarr", "show", "/series?tvdbId="+fmt.Sprint(tvdb)
	default:
		return "", "", "", false
	}
	if !r.enabled(app) || !r.running(ctx, app) {
		return "", "", "", false
	}
	a, err := r.client(app)
	if err != nil {
		return "", "", "", false
	}
	var items []struct {
		Title      string
		Path       string
		HasFile    bool
		Statistics struct{ EpisodeFileCount int }
	}
	if a.get(ctx, query, &items) != nil || len(items) == 0 || items[0].Path == "" {
		return "", "", "", false
	}
	it := items[0]
	return it.Title, it.Path, kind, it.HasFile || it.Statistics.EpisodeFileCount > 0
}

// plexFolder is the library of the right kind that holds folder, and the
// folder as Plex sees it (a Plex outside the stack may mount the share
// elsewhere).
func plexFolder(sections []plex.Section, kind, folder string) (section, where string, ok bool) {
	where = folder
	if from, to := plexMap(sections, kind, path.Dir(folder)); from != "" {
		where = to + strings.TrimPrefix(folder, from)
	}
	for _, s := range sections {
		if s.Type != kind {
			continue
		}
		for _, l := range s.Locations {
			if root := strings.TrimSuffix(l.Path, "/") + "/"; strings.HasPrefix(where, root) {
				return s.Key, where, true
			}
		}
	}
	return "", "", false
}
