package media

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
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

// request adds who asked for the item in Seerr, and links to it there.
func (l *lookup) request(ctx context.Context) {
	tmdb := l.ids["tmdb"]
	if tmdb == "" || (l.d.Kind != "movie" && !l.show) {
		return
	}
	a, err := l.s.Locate(ctx, "seerr")
	if err != nil {
		l.fail("Seerr", err)
		return
	}
	kind := "movie"
	if l.show {
		kind = "tv"
	}
	path := "/" + kind + "/" + url.PathEscape(tmdb)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.Base+"/api/v1"+path, nil)
	if err != nil {
		return
	}
	req.Header.Set("X-Api-Key", a.Key)
	var item struct {
		MediaInfo *struct {
			Requests []seerrRequest `json:"requests"`
		} `json:"mediaInfo"`
	}
	if err := l.s.getJSON(req, &item); err != nil {
		if !errors.Is(err, ErrNotFound) {
			l.fail("Seerr", err)
		}
		return
	}
	if item.MediaInfo == nil || len(item.MediaInfo.Requests) == 0 {
		return
	}
	rs := item.MediaInfo.Requests
	latest := slices.MaxFunc(rs, func(a, b seerrRequest) int { return cmp.Compare(a.CreatedAt, b.CreatedAt) })
	l.d.Request = &RequestInfo{By: latest.RequestedBy.DisplayName, Date: latest.CreatedAt,
		Status: cmp.Or(requestStatus[latest.Status], "pending"), Count: len(rs)}
	l.link("seerr", path)
}
