package tautulli

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// maxPlays caps how much history one summary reads.
const maxPlays = 100_000

// How long answers are reused: history changes only when a play ends.
const (
	historyTTL  = 2 * time.Minute
	listTTL     = 5 * time.Minute
	activityTTL = 5 * time.Second
)

// Summary charts a range's plays, of one user when user (an ID) is set,
// else of everyone.
func (c *Client) Summary(ctx context.Context, r Range, user string) (Summary, error) {
	q := url.Values{"length": {strconv.Itoa(maxPlays)}, "order_column": {"date"}, "order_dir": {"desc"}}
	after, before := r.bounds(true)
	setRange(q, after, before)
	if user != "" {
		q.Set("user_id", user)
	}
	var page struct {
		Filtered int    `json:"recordsFiltered"`
		Data     []Play `json:"data"`
	}
	if err := c.Call(ctx, "get_history", q, historyTTL, &page); err != nil {
		return Summary{}, err
	}
	users, err := c.Users(ctx)
	if err != nil {
		return Summary{}, err
	}
	s := Summarize(page.Data, r, users)
	s.Partial = page.Filtered > len(page.Data)
	if s.Cards, err = c.cards(ctx, r, url.Values{"user_id": {user}}, 10); err != nil {
		return Summary{}, err
	}
	s.Since, err = c.since(ctx)
	return s, err
}

// since is when the first play Tautulli recorded started.
func (c *Client) since(ctx context.Context) (int64, error) {
	q := url.Values{"length": {"1"}, "order_column": {"date"}, "order_dir": {"asc"}}
	var page struct{ Data []Play }
	if err := c.Call(ctx, "get_history", q, listTTL, &page); err != nil || len(page.Data) == 0 {
		return 0, err
	}
	return int64(page.Data[0].Started), nil
}

// cards are Tautulli's top lists for a range. q filters them (user_id or
// section_id; empty means all).
func (c *Client) cards(ctx context.Context, r Range, q url.Values, count int) ([]Card, error) {
	q = clone(q)
	for k, v := range q {
		if len(v) == 0 || v[0] == "" {
			delete(q, k)
		}
	}
	q.Set("stats_count", strconv.Itoa(count))
	if r.All() {
		q.Set("time_range", "36500")
	} else {
		after, before := r.bounds(false)
		q.Set("after", after)
		q.Set("before", before)
	}
	out := []Card{}
	return out, c.Call(ctx, "get_home_stats", q, historyTTL, &out)
}

// Users are every Plex user Tautulli knows, with all-time totals.
func (c *Client) Users(ctx context.Context) ([]User, error) {
	var page struct{ Data []User }
	err := c.Call(ctx, "get_users_table", url.Values{"length": {"10000"}, "order_column": {"friendly_name"}}, listTTL, &page)
	if page.Data == nil {
		page.Data = []User{}
	}
	return page.Data, err
}

// Media is the libraries and the range's top titles.
type Media struct {
	Libraries []Library `json:"libraries"`
	Cards     []Card    `json:"cards"`
}

// Media lists the libraries and the range's top titles, in one library
// when section (an ID) is set.
func (c *Client) Media(ctx context.Context, r Range, section string) (Media, error) {
	var libs struct{ Data []Library }
	if err := c.Call(ctx, "get_libraries_table", url.Values{"length": {"1000"}}, listTTL, &libs); err != nil {
		return Media{}, err
	}
	m := Media{Libraries: libs.Data}
	if m.Libraries == nil {
		m.Libraries = []Library{}
	}
	var err error
	m.Cards, err = c.cards(ctx, r, url.Values{"section_id": {section}}, 25)
	return m, err
}

// HistoryQuery filters and pages the history.
type HistoryQuery struct {
	User      string // an ID, or "" for everyone
	MediaType string // movie, episode, track, live or "" for all
	Search    string
	Start     int
	Length    int
}

// HistoryPage is one page of plays, newest first.
type HistoryPage struct {
	Total int    `json:"total" doc:"Plays matching the filters"`
	Rows  []Play `json:"rows"`
}

// History pages through a range's plays. Tautulli reads the range in its
// own time zone, so its edges can differ from the charts' by hours.
func (c *Client) History(ctx context.Context, r Range, h HistoryQuery) (HistoryPage, error) {
	q := url.Values{"start": {strconv.Itoa(h.Start)}, "length": {strconv.Itoa(h.Length)},
		"order_column": {"date"}, "order_dir": {"desc"}}
	after, before := r.bounds(false)
	setRange(q, after, before)
	if h.User != "" {
		q.Set("user_id", h.User)
	}
	if h.MediaType != "" {
		q.Set("media_type", h.MediaType)
	}
	if h.Search != "" {
		q.Set("search", h.Search)
	}
	var page struct {
		Filtered int    `json:"recordsFiltered"`
		Data     []Play `json:"data"`
	}
	err := c.Call(ctx, "get_history", q, activityTTL, &page)
	if page.Data == nil {
		page.Data = []Play{}
	}
	return HistoryPage{page.Filtered, page.Data}, err
}

// Activity is what's streaming now.
func (c *Client) Activity(ctx context.Context) (Activity, error) {
	var a Activity
	err := c.Call(ctx, "get_activity", nil, activityTTL, &a)
	if a.Sessions == nil {
		a.Sessions = []Session{}
	}
	return a, err
}

func setRange(q url.Values, after, before string) {
	if after != "" {
		q.Set("after", after)
	}
	q.Set("before", before)
}
