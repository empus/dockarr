// Package media gathers what each app knows about one film, show or other
// library item for its details panel: Plex's metadata and file, Tautulli's
// plays, Sonarr's or Radarr's view of it, and Seerr's request. An item is
// named by its Plex rating key, its ID in Sonarr or Radarr, or its TMDB ID
// (through Seerr); the other apps are found through its TVDB, TMDB or IMDb
// ID.
package media

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/plex"
	"github.com/empus/dockarr/internal/safehttp"
	"github.com/empus/dockarr/internal/tautulli"
	"github.com/empus/dockarr/internal/wiring"
)

// The apps that send downloads.
const (
	Sonarr = "sonarr"
	Radarr = "radarr"
)

// Ref names an item: by its Plex rating key, by its series' or film's ID
// in Sonarr or Radarr (with an episode's ID in Sonarr), or by its TMDB ID
// and type (movie or tv), as Seerr knows it.
type Ref struct {
	Plex    string
	App     string
	ID      int
	Episode int
	TMDB    int
	Type    string
}

func (r Ref) key() string {
	return fmt.Sprintf("%s|%s|%d|%d|%d|%s", r.Plex, r.App, r.ID, r.Episode, r.TMDB, r.Type)
}

// ErrNotFound means the app that names the item doesn't have it.
var ErrNotFound = errors.New("not found")

// ErrNoPlex means no Plex server has been picked yet.
var ErrNoPlex = errors.New("Plex isn't set up yet: pick a server in Settings → Plex")

// Service looks items up. Answers are kept for a couple of minutes, so
// opening the same item again is instant.
type Service struct {
	// Locate returns how to reach Sonarr, Radarr or Seerr, or
	// wiring.ErrDisabled when it's off.
	Locate func(ctx context.Context, id string) (wiring.Access, error)
	// Plex returns the Plex server, or wiring.ErrDisabled before one is picked.
	Plex     func(ctx context.Context) (*plex.PMS, error)
	Tautulli *tautulli.Client
	HTTP     *http.Client

	mu      sync.Mutex
	cache   map[string]cachedDetails
	machine string // the Plex server's ID, for links
}

type cachedDetails struct {
	d  Details
	at time.Time
}

const ttl = 2 * time.Minute

// New returns a service that reaches the apps through w and Tautulli
// through t.
func New(w *wiring.Wirer, t *tautulli.Client) *Service {
	return &Service{Locate: w.Access, Plex: w.Plex, Tautulli: t, HTTP: safehttp.Client(8 * time.Second),
		cache: map[string]cachedDetails{}}
}

// lookup is one Lookup in progress.
type lookup struct {
	s   *Service
	d   Details
	pms *plex.PMS
	// What the item is known as elsewhere, to find it in the other apps.
	ids  map[string]string // tvdb, tmdb, imdb
	show bool              // a show, season or episode (else a film)
	// The episode's season and number, to find it in the other app.
	season, episode int
	episodeID       int  // in Sonarr
	profileID       int  // the series' or film's quality profile
	seerrRead       bool // Seerr named the item, so its request is known
	mu              sync.Mutex
}

func (l *lookup) fail(app string, err error) {
	if err == nil || errors.Is(err, wiring.ErrDisabled) {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.d.Errors = append(l.d.Errors, app+": "+err.Error())
}

func (l *lookup) link(app, url string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.d.Links = append(l.d.Links, Link{App: app, URL: url})
}

// Lookup returns what every app knows about the item. It fails only when
// the app that names the item can't be read or doesn't have it; the other
// apps' problems are listed in Errors.
func (s *Service) Lookup(ctx context.Context, ref Ref) (Details, error) {
	s.mu.Lock()
	c, ok := s.cache[ref.key()]
	s.mu.Unlock()
	if ok && time.Since(c.at) < ttl {
		return c.d, nil
	}
	l := &lookup{s: s, ids: map[string]string{}, d: Details{Genres: []string{}, Directors: []string{}, Cast: []string{},
		Ratings: []Rating{}, Links: []Link{}, Errors: []string{}}}
	pms, err := s.Plex(ctx)
	switch {
	case err == nil:
		l.pms = pms
	case ref.Plex == "":
	case errors.Is(err, wiring.ErrDisabled):
		return Details{}, ErrNoPlex
	default:
		return Details{}, fmt.Errorf("Plex: %w", err)
	}

	// First the app that names the item, then the others from its IDs.
	switch {
	case ref.Plex != "":
		if err := l.fromPlex(ctx, ref.Plex); err != nil {
			return Details{}, err
		}
		l.fromArr(ctx)
	case ref.App == Sonarr || ref.App == Radarr:
		if err := l.fromArrID(ctx, ref); err != nil {
			return Details{}, err
		}
		l.findInPlex(ctx)
	case ref.TMDB > 0:
		l.ids["tmdb"], l.show, l.d.Kind = strconv.Itoa(ref.TMDB), ref.Type == "tv", "movie"
		if l.show {
			l.d.Kind = "show"
		}
		if err := l.fromSeerr(ctx); err != nil {
			return Details{}, err
		}
		l.fromArr(ctx)
		l.findInPlex(ctx)
	default:
		return Details{}, errors.New("name an item by its Plex key, its Sonarr or Radarr ID, or its TMDB ID")
	}

	var wg sync.WaitGroup
	wg.Go(func() { l.watchers(ctx) })
	wg.Go(func() { l.request(ctx) })
	wg.Go(func() { l.grabbed(ctx) })
	wg.Go(func() { l.profile(ctx) })
	wg.Wait()

	s.mu.Lock()
	for k, c := range s.cache {
		if time.Since(c.at) >= ttl {
			delete(s.cache, k)
		}
	}
	s.cache[ref.key()] = cachedDetails{l.d, time.Now()}
	s.mu.Unlock()
	return l.d, nil
}

// addRating adds a score unless that source already has one.
func (l *lookup) addRating(source string, value float64, percent bool) {
	if value <= 0 {
		return
	}
	for _, r := range l.d.Ratings {
		if r.Source == source {
			return
		}
	}
	v := strconv.FormatFloat(value, 'f', 1, 64)
	if percent {
		v = strconv.Itoa(int(value+0.5)) + "%"
	}
	l.d.Ratings = append(l.d.Ratings, Rating{Source: source, Value: v})
}

// firstN returns up to n of the tags' names.
func firstN(tags []plex.Tag, n int) []string {
	out := []string{}
	for _, t := range tags {
		if len(out) == n {
			break
		}
		out = append(out, t.Tag)
	}
	return out
}
