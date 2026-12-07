package media

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/empus/dockarr/internal/tautulli"
)

// watchers adds who watched the item in Plex, from Tautulli's history.
func (l *lookup) watchers(ctx context.Context) {
	if l.d.Plex == nil || l.s.Tautulli == nil {
		return
	}
	by := "rating_key"
	switch l.d.Kind {
	case "show", "artist":
		by = "grandparent_rating_key"
	case "season", "album":
		by = "parent_rating_key"
	}
	q := url.Values{by: {l.d.Plex.Key}, "length": {"1000"}, "order_column": {"date"}, "order_dir": {"desc"}}
	var page struct {
		Total tautulli.Num    `json:"recordsFiltered"`
		Data  []tautulli.Play `json:"data"`
	}
	if err := l.s.Tautulli.Call(ctx, "get_history", q, time.Minute, &page); err != nil {
		if !errors.Is(err, tautulli.ErrNoKey) {
			l.fail("Tautulli", err)
		}
		return
	}
	p := l.d.Plex
	p.Counted, p.Plays = true, max(int(page.Total), len(page.Data))
	plays := map[string]int{}
	for _, r := range page.Data {
		p.Seconds += int(r.PlaySeconds)
		p.Last = max(p.Last, int64(r.Started))
		plays[string(r.User)]++
	}
	for name, n := range plays {
		p.Watchers = append(p.Watchers, Watcher{Name: name, Plays: n})
	}
	slices.SortFunc(p.Watchers, func(a, b Watcher) int {
		return cmp.Or(b.Plays-a.Plays, cmp.Compare(a.Name, b.Name))
	})
}

var requestStatus = map[int]string{1: "pending", 2: "approved", 3: "declined", 4: "failed", 5: "completed"}

type seerrRequest struct {
	Status      int    `json:"status"`
	CreatedAt   string `json:"createdAt"`
	RequestedBy struct {
		DisplayName string `json:"displayName"`
	} `json:"requestedBy"`
}

// seerrItem is Seerr's film or show (from TMDB), with its requests.
type seerrItem struct {
	Title          string  `json:"title"` // a film
	Name           string  `json:"name"`  // a show
	Overview       string  `json:"overview"`
	Tagline        string  `json:"tagline"`
	ReleaseDate    string  `json:"releaseDate"`
	FirstAirDate   string  `json:"firstAirDate"`
	Runtime        int     `json:"runtime"`
	EpisodeRunTime []int   `json:"episodeRunTime"`
	PosterPath     string  `json:"posterPath"`
	Vote           float64 `json:"voteAverage"`
	Genres         []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Networks []struct {
		Name string `json:"name"`
	} `json:"networks"`
	Companies []struct {
		Name string `json:"name"`
	} `json:"productionCompanies"`
	ExternalIDs struct {
		IMDb string `json:"imdbId"`
		TVDB int    `json:"tvdbId"`
	} `json:"externalIds"`
	Credits struct {
		Cast []struct {
			Name string `json:"name"`
		} `json:"cast"`
	} `json:"credits"`
	MediaInfo *struct {
		Requests []seerrRequest `json:"requests"`
	} `json:"mediaInfo"`
}

// seerr reads the film or show from Seerr by its TMDB ID, and its path there.
func (l *lookup) seerr(ctx context.Context) (seerrItem, string, error) {
	kind := "movie"
	if l.show {
		kind = "tv"
	}
	path := "/" + kind + "/" + url.PathEscape(l.ids["tmdb"])
	a, err := l.s.Locate(ctx, "seerr")
	if err != nil {
		return seerrItem{}, path, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.Base+"/api/v1"+path, nil)
	if err != nil {
		return seerrItem{}, path, err
	}
	req.Header.Set("X-Api-Key", a.Key)
	var item seerrItem
	return item, path, l.s.getJSON(req, &item)
}

// fromSeerr reads the film or show Seerr names by its TMDB ID: for a
// request that no other app has yet.
func (l *lookup) fromSeerr(ctx context.Context) error {
	item, path, err := l.seerr(ctx)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return err
		}
		return fmt.Errorf("Seerr: %w", err)
	}
	l.seerrRead = true
	d := &l.d
	d.Title, d.Summary, d.Tagline = cmp.Or(item.Title, item.Name), item.Overview, item.Tagline
	if date := cmp.Or(item.ReleaseDate, item.FirstAirDate); len(date) >= 4 {
		d.Year, _ = strconv.Atoi(date[:4])
	}
	d.Minutes = item.Runtime
	if len(item.EpisodeRunTime) > 0 {
		d.Minutes = cmp.Or(d.Minutes, item.EpisodeRunTime[0])
	}
	if item.PosterPath != "" {
		d.Poster = "https://image.tmdb.org/t/p/w342" + item.PosterPath
	}
	for _, g := range item.Genres[:min(len(item.Genres), 5)] {
		d.Genres = append(d.Genres, g.Name)
	}
	for _, c := range item.Credits.Cast[:min(len(item.Credits.Cast), 6)] {
		d.Cast = append(d.Cast, c.Name)
	}
	if len(item.Networks) > 0 {
		d.Studio = item.Networks[0].Name
	} else if len(item.Companies) > 0 {
		d.Studio = item.Companies[0].Name
	}
	l.addRating("TMDB", item.Vote, false)
	l.ids["imdb"], l.ids["tvdb"] = item.ExternalIDs.IMDb, nonzero(item.ExternalIDs.TVDB)
	l.setRequest(item)
	l.link("seerr", path)
	return nil
}

// request adds who asked for the item in Seerr, and links to it there.
func (l *lookup) request(ctx context.Context) {
	if l.seerrRead || l.ids["tmdb"] == "" || (l.d.Kind != "movie" && !l.show) {
		return
	}
	item, path, err := l.seerr(ctx)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			l.fail("Seerr", err)
		}
		return
	}
	if l.setRequest(item) {
		l.link("seerr", path)
	}
}

// setRequest adds the latest request, if anyone asked for it.
func (l *lookup) setRequest(item seerrItem) bool {
	if item.MediaInfo == nil || len(item.MediaInfo.Requests) == 0 {
		return false
	}
	rs := item.MediaInfo.Requests
	latest := slices.MaxFunc(rs, func(a, b seerrRequest) int { return cmp.Compare(a.CreatedAt, b.CreatedAt) })
	l.d.Request = &RequestInfo{By: latest.RequestedBy.DisplayName, Date: latest.CreatedAt,
		Status: cmp.Or(requestStatus[latest.Status], "pending"), Count: len(rs)}
	return true
}
