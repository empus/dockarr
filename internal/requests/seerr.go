package requests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SeerrUser is a Seerr user, for linking a bot user to.
type SeerrUser struct {
	ID          int    `json:"id"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email,omitempty"`
	Plex        string `json:"plexUsername,omitempty"`
	Username    string `json:"username,omitempty"`
}

// Users lists every Seerr user.
func (c *Client) Users(ctx context.Context) ([]SeerrUser, error) {
	var out []SeerrUser
	for page := 0; page < 50; page++ {
		var raw struct {
			PageInfo struct{ Pages int }
			Results  []SeerrUser
		}
		if err := c.call(ctx, http.MethodGet, fmt.Sprintf("/user?take=100&skip=%d&sort=displayname", page*100), &raw); err != nil {
			return nil, err
		}
		out = append(out, raw.Results...)
		if page+1 >= raw.PageInfo.Pages {
			break
		}
	}
	return out, nil
}

// Media statuses, as Seerr numbers them.
const (
	StatusUnknown    = 1
	StatusPending    = 2
	StatusProcessing = 3
	StatusPartial    = 4
	StatusAvailable  = 5
	StatusBlocked    = 6
	StatusDeleted    = 7
)

// Result is one search result: a film or a show.
type Result struct {
	TmdbID int    `json:"id"`
	Type   string `json:"mediaType"`
	Title  string `json:"title"`
	Year   string `json:"year"`
	Status int    `json:"status" doc:"Seerr's media status; 0 when Seerr doesn't know it yet"`
	Plex   string `json:"plex,omitempty" doc:"A link to it in Plex's web app, when it's in the library"`
}

// Search finds films and shows. Seerr also understands "tmdb:603",
// "tvdb:81189", "imdb:tt0133093" and "year:1999".
func (c *Client) Search(ctx context.Context, query string) ([]Result, error) {
	var raw struct {
		Results []struct {
			ID           int
			MediaType    string
			Title, Name  string
			ReleaseDate  string
			FirstAirDate string
			MediaInfo    *struct {
				Status   int
				MediaURL string `json:"mediaUrl"`
			}
		}
	}
	if err := c.call(ctx, http.MethodGet, "/search?page=1&query="+url.PathEscape(query), &raw); err != nil {
		return nil, err
	}
	out := []Result{}
	for _, r := range raw.Results {
		if r.MediaType != "movie" && r.MediaType != "tv" {
			continue
		}
		res := Result{TmdbID: r.ID, Type: r.MediaType, Title: r.Title + r.Name}
		if d := r.ReleaseDate + r.FirstAirDate; len(d) >= 4 {
			res.Year = d[:4]
		}
		if r.MediaInfo != nil {
			res.Status, res.Plex = r.MediaInfo.Status, r.MediaInfo.MediaURL
		}
		out = append(out, res)
	}
	return out, nil
}

// Season is one of a show's seasons and where it stands in Seerr.
type Season struct {
	Number    int  `json:"number"`
	Episodes  int  `json:"episodes"`
	Status    int  `json:"status" doc:"Seerr's media status for the season; 0 when unknown"`
	Requested bool `json:"requested" doc:"In an open request"`
}

// Show is a show's seasons, for picking what to request.
type Show struct {
	TmdbID  int      `json:"tmdbId"`
	TvdbID  int      `json:"tvdbId"`
	Title   string   `json:"title"`
	Year    string   `json:"year"`
	Status  int      `json:"status"`
	Seasons []Season `json:"seasons" doc:"Seasons with episodes, specials (season 0) left out"`
}

// Show reads a show's seasons and which are available or already requested.
func (c *Client) Show(ctx context.Context, tmdbID int) (Show, error) {
	var raw struct {
		ID           int
		Name         string
		FirstAirDate string
		ExternalIDs  struct{ TvdbID int } `json:"externalIds"`
		Seasons      []struct{ SeasonNumber, EpisodeCount int }
		MediaInfo    *struct {
			Status   int
			Seasons  []struct{ SeasonNumber, Status int }
			Requests []struct {
				Status  int
				Is4K    bool `json:"is4k"`
				Seasons []struct{ SeasonNumber int }
			}
		}
	}
	if err := c.call(ctx, http.MethodGet, "/tv/"+strconv.Itoa(tmdbID), &raw); err != nil {
		return Show{}, err
	}
	s := Show{TmdbID: raw.ID, TvdbID: raw.ExternalIDs.TvdbID, Title: raw.Name}
	if len(raw.FirstAirDate) >= 4 {
		s.Year = raw.FirstAirDate[:4]
	}
	status, requested := map[int]int{}, map[int]bool{}
	if mi := raw.MediaInfo; mi != nil {
		s.Status = mi.Status
		for _, ss := range mi.Seasons {
			status[ss.SeasonNumber] = ss.Status
		}
		for _, r := range mi.Requests {
			if r.Is4K || r.Status == 3 || r.Status == 5 { // declined or completed
				continue
			}
			for _, ss := range r.Seasons {
				requested[ss.SeasonNumber] = true
			}
		}
	}
	for _, ss := range raw.Seasons {
		if ss.SeasonNumber == 0 || ss.EpisodeCount == 0 {
			continue
		}
		s.Seasons = append(s.Seasons, Season{Number: ss.SeasonNumber, Episodes: ss.EpisodeCount,
			Status: status[ss.SeasonNumber], Requested: requested[ss.SeasonNumber]})
	}
	return s, nil
}

// MovieStatus is a film's title, year and Seerr status.
func (c *Client) MovieStatus(ctx context.Context, tmdbID int) (Result, error) {
	var raw struct {
		ID          int
		Title       string
		ReleaseDate string
		MediaInfo   *struct{ Status int }
	}
	if err := c.call(ctx, http.MethodGet, "/movie/"+strconv.Itoa(tmdbID), &raw); err != nil {
		return Result{}, err
	}
	r := Result{TmdbID: raw.ID, Type: "movie", Title: raw.Title}
	if len(raw.ReleaseDate) >= 4 {
		r.Year = raw.ReleaseDate[:4]
	}
	if raw.MediaInfo != nil {
		r.Status = raw.MediaInfo.Status
	}
	return r, nil
}

// NewRequest is what to request: a film, or a show's seasons (nil for all).
type NewRequest struct {
	Type    string
	TmdbID  int
	TvdbID  int
	Seasons []int
}

// Created is the request Seerr made.
type Created struct {
	ID     int
	Status string // pending or approved
}

// Errors Seerr gives for a request it won't make.
var (
	ErrNoPermission = errors.New("that Seerr user isn't allowed to request this, or has used their quota")
	ErrDuplicate    = errors.New("that's already requested")
	ErrNothingNew   = errors.New("every season asked for is already available or requested")
)

// Request asks Seerr for a film or seasons, as the Seerr user asUser: their
// permissions, auto-approval and quota apply.
func (c *Client) Request(ctx context.Context, asUser int, r NewRequest) (Created, error) {
	body := map[string]any{"mediaType": r.Type, "mediaId": r.TmdbID}
	if r.Type == "tv" {
		if r.TvdbID > 0 {
			body["tvdbId"] = r.TvdbID
		}
		if r.Seasons == nil {
			body["seasons"] = "all"
		} else {
			body["seasons"] = r.Seasons
		}
	}
	var raw struct {
		ID      int
		Status  int
		Message string
	}
	err := c.do(ctx, http.MethodPost, "/request", asUser, body, &raw)
	var se *statusError
	switch {
	case errors.As(err, &se) && se.code == http.StatusForbidden:
		if se.msg != "" {
			return Created{}, fmt.Errorf("Seerr: %s", se.msg)
		}
		return Created{}, ErrNoPermission
	case errors.As(err, &se) && se.code == http.StatusConflict:
		return Created{}, ErrDuplicate
	case err != nil:
		return Created{}, err
	case raw.ID == 0:
		return Created{}, ErrNothingNew // Seerr answers 202 when there's nothing left to request
	}
	return Created{ID: raw.ID, Status: statuses[raw.Status]}, nil
}

// Query narrows a request list.
type Query struct {
	Filter      string // all, pending, approved, available, processing, failed…
	RequestedBy int    // a Seerr user ID, or 0 for anyone
	Modified    bool   // newest change first, instead of newest request
	Take        int
}

// Find lists requests, with titles.
func (c *Client) Find(ctx context.Context, q Query) ([]Request, error) {
	if q.Take <= 0 {
		q.Take = 20
	}
	v := url.Values{"take": {strconv.Itoa(q.Take)}, "skip": {"0"}, "filter": {cmpOr(q.Filter, "all")}}
	if q.RequestedBy > 0 {
		v.Set("requestedBy", strconv.Itoa(q.RequestedBy))
	}
	if q.Modified {
		v.Set("sort", "modified")
	}
	page, err := c.list(ctx, v)
	return page.Requests, err
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// PublicURL is the address Seerr's users reach it at (its application
// URL), cached for an hour; "" when it isn't set.
func (c *Client) PublicURL(ctx context.Context) string {
	c.urlMu.Lock()
	defer c.urlMu.Unlock()
	if time.Since(c.urlAt) < time.Hour {
		return c.url
	}
	var raw struct {
		ApplicationURL string `json:"applicationUrl"`
	}
	if c.call(ctx, http.MethodGet, "/settings/main", &raw) == nil {
		c.url, c.urlAt = strings.TrimRight(raw.ApplicationURL, "/"), time.Now()
	}
	return c.url
}

// urlCache is PublicURL's cache.
type urlCache struct {
	urlMu sync.Mutex
	url   string
	urlAt time.Time
}
