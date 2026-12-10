// Package requests reads Seerr's requests and approves or declines them,
// for the Requests page. Seerr's request list doesn't carry titles, so each
// title's name, year and poster are read once and kept for a day.
package requests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/safehttp"
	"github.com/empus/dockarr/internal/wiring"
)

// Locate returns how to reach Seerr, or wiring.ErrDisabled when it's off.
type Locate func(ctx context.Context, id string) (wiring.Access, error)

// Request is one request.
type Request struct {
	ID          int       `json:"id"`
	TmdbID      int       `json:"tmdbId" doc:"The film's or show's TMDB ID"`
	Type        string    `json:"type" enum:"movie,tv"`
	Title       string    `json:"title"`
	Year        string    `json:"year,omitempty"`
	Poster      string    `json:"poster,omitempty" doc:"TMDB poster path, e.g. /abc.jpg"`
	Status      string    `json:"status" enum:"pending,approved,declined,failed,completed"`
	Media       string    `json:"media" enum:"unknown,pending,processing,partial,available,deleted" doc:"Whether it's in the library yet"`
	Seasons     []int     `json:"seasons" doc:"The seasons asked for (TV)"`
	Is4K        bool      `json:"is4k"`
	RequestedBy string    `json:"requestedBy"`
	Created     time.Time `json:"created"`
}

// Page is one page of requests.
type Page struct {
	Requests []Request `json:"requests"`
	Pages    int       `json:"pages"`
	Total    int       `json:"total"`
	Pending  int       `json:"pending" doc:"Requests waiting for approval"`
}

// Client reads and acts on Seerr's requests.
type Client struct {
	locate Locate
	hc     *http.Client

	mu     sync.Mutex
	titles map[string]title // "movie/603" → its details
}

type title struct {
	name, year, poster string
	at                 time.Time
}

// New returns a client that finds Seerr with locate.
func New(locate Locate) *Client {
	return &Client{locate: locate, hc: safehttp.Client(15 * time.Second), titles: map[string]title{}}
}

const pageSize = 20

var (
	statuses = map[int]string{1: "pending", 2: "approved", 3: "declined", 4: "failed", 5: "completed"}
	media    = map[int]string{2: "pending", 3: "processing", 4: "partial", 5: "available", 7: "deleted"}
)

// List returns a page (from 1) of requests, newest first.
func (c *Client) List(ctx context.Context, filter string, page int) (Page, error) {
	var raw struct {
		PageInfo struct{ Pages, Results int }
		Results  []struct {
			ID     int
			Status int
			Is4K   bool `json:"is4k"`
			Media  struct {
				TmdbID    int    `json:"tmdbId"`
				MediaType string `json:"mediaType"`
				Status    int
			}
			Seasons     []struct{ SeasonNumber int }
			RequestedBy struct{ DisplayName string }
			CreatedAt   time.Time
		}
	}
	q := url.Values{"take": {strconv.Itoa(pageSize)}, "skip": {strconv.Itoa((max(page, 1) - 1) * pageSize)}, "filter": {filter}, "sort": {"added"}}
	if err := c.call(ctx, http.MethodGet, "/request?"+q.Encode(), &raw); err != nil {
		return Page{}, err
	}
	out := Page{Requests: []Request{}, Pages: raw.PageInfo.Pages, Total: raw.PageInfo.Results}
	var counts struct{ Pending int }
	if err := c.call(ctx, http.MethodGet, "/request/count", &counts); err == nil {
		out.Pending = counts.Pending
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	out.Requests = make([]Request, len(raw.Results))
	for i, r := range raw.Results {
		req := Request{ID: r.ID, TmdbID: r.Media.TmdbID, Type: r.Media.MediaType, Status: statuses[r.Status], Media: media[r.Media.Status],
			Seasons: []int{}, Is4K: r.Is4K, RequestedBy: r.RequestedBy.DisplayName, Created: r.CreatedAt}
		if req.Media == "" {
			req.Media = "unknown"
		}
		for _, s := range r.Seasons {
			req.Seasons = append(req.Seasons, s.SeasonNumber)
		}
		out.Requests[i] = req
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			t := c.title(ctx, r.Media.MediaType, r.Media.TmdbID)
			out.Requests[i].Title, out.Requests[i].Year, out.Requests[i].Poster = t.name, t.year, t.poster
		})
	}
	wg.Wait()
	return out, nil
}

// title returns a movie's or show's details, from the cache when it has
// them from the last day. A title that can't be read is shown by its ID.
func (c *Client) title(ctx context.Context, kind string, id int) title {
	key := kind + "/" + strconv.Itoa(id)
	c.mu.Lock()
	t, ok := c.titles[key]
	c.mu.Unlock()
	if ok && time.Since(t.at) < 24*time.Hour {
		return t
	}
	var d struct {
		Title, Name, ReleaseDate, FirstAirDate, PosterPath string
	}
	if kind != "movie" && kind != "tv" || c.call(ctx, http.MethodGet, "/"+key, &d) != nil {
		return title{name: "TMDB " + strconv.Itoa(id)}
	}
	date := d.ReleaseDate + d.FirstAirDate
	t = title{name: d.Title + d.Name, poster: d.PosterPath, at: time.Now()}
	if len(date) >= 4 {
		t.year = date[:4]
	}
	c.mu.Lock()
	c.titles[key] = t
	c.mu.Unlock()
	return t
}

// ErrNotPending means the request was already approved or declined.
var ErrNotPending = errors.New("that request isn't waiting for approval any more")

// Decide approves or declines a pending request.
func (c *Client) Decide(ctx context.Context, id int, approve bool) error {
	verb := "decline"
	if approve {
		verb = "approve"
	}
	err := c.call(ctx, http.MethodPost, fmt.Sprintf("/request/%d/%s", id, verb), nil)
	var se *statusError
	if errors.As(err, &se) && (se.code == http.StatusNotFound || se.code == http.StatusBadRequest) {
		return ErrNotPending
	}
	return err
}

type statusError struct {
	code int
	msg  string
}

func (e *statusError) Error() string { return fmt.Sprintf("Seerr: HTTP %d %s", e.code, e.msg) }

func (c *Client) call(ctx context.Context, method, path string, out any) error {
	a, err := c.locate(ctx, "seerr")
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, a.Base+"/api/v1"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", a.Key)
	resp, err := c.hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // leave out the URL
		}
		return fmt.Errorf("Seerr: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode/100 != 2 {
		var e struct{ Message string }
		_ = json.Unmarshal(raw, &e)
		return &statusError{resp.StatusCode, e.Message}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}
