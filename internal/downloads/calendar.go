package downloads

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"time"
)

// Episode is an episode airing soon, from Sonarr's calendar.
type Episode struct {
	Series  string    `json:"series"`
	Code    string    `json:"code" doc:"e.g. S02E07"`
	Title   string    `json:"title"`
	Air     time.Time `json:"air"`
	HasFile bool      `json:"hasFile"`
}

// Upcoming lists monitored episodes airing in the next days days.
func (h *Hub) Upcoming(ctx context.Context, days int) ([]Episode, error) {
	a, err := h.arr(ctx, Sonarr)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	q := url.Values{"start": {now.Format(time.RFC3339)}, "end": {now.AddDate(0, 0, days).Format(time.RFC3339)},
		"includeSeries": {"true"}, "unmonitored": {"false"}}
	var raw []struct {
		SeasonNumber, EpisodeNumber int
		Title                       string
		AirDateUtc                  time.Time
		HasFile                     bool
		Series                      struct{ Title string }
	}
	if err := a.get(ctx, "/api/v3/calendar?"+q.Encode(), &raw); err != nil {
		return nil, err
	}
	out := make([]Episode, len(raw))
	for i, r := range raw {
		out[i] = Episode{Series: r.Series.Title, Code: fmt.Sprintf("S%02dE%02d", r.SeasonNumber, r.EpisodeNumber),
			Title: r.Title, Air: r.AirDateUtc, HasFile: r.HasFile}
	}
	slices.SortFunc(out, func(a, b Episode) int { return cmp.Compare(a.Air.Unix(), b.Air.Unix()) })
	return out, nil
}
