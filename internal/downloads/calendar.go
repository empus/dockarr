package downloads

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/empus/dockarr/internal/wiring"
)

// Episode is an episode airing soon, from Sonarr's calendar.
type Episode struct {
	Series  string    `json:"series"`
	Code    string    `json:"code" doc:"e.g. S02E07"`
	Title   string    `json:"title"`
	Air     time.Time `json:"air"`
	HasFile bool      `json:"hasFile"`
}

// CalendarItem is an episode airing, or a film reaching cinemas or its
// digital or physical release, at Date.
type CalendarItem struct {
	App       string    `json:"app" enum:"sonarr,radarr"`
	ID        int       `json:"id" doc:"The series' or film's ID in its app, for its poster"`
	Title     string    `json:"title" doc:"The series, or the film with its year"`
	Code      string    `json:"code,omitempty" doc:"e.g. S02E07, for an episode"`
	Episode   string    `json:"episode,omitempty" doc:"The episode's title"`
	EpisodeID int       `json:"episodeId,omitempty" doc:"The episode's ID in Sonarr"`
	Release   string    `json:"release" enum:"air,cinemas,digital,physical"`
	Date      time.Time `json:"date"`
	HasFile   bool      `json:"hasFile"`
}

// Upcoming lists monitored episodes airing in the next days days.
func (h *Hub) Upcoming(ctx context.Context, days int) ([]Episode, error) {
	a, err := h.arr(ctx, Sonarr)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	items, err := a.episodes(ctx, now, now.AddDate(0, 0, days))
	if err != nil {
		return nil, err
	}
	sortCalendar(items)
	out := make([]Episode, len(items))
	for i, it := range items {
		out[i] = Episode{Series: it.Title, Code: it.Code, Title: it.Episode, Air: it.Date, HasFile: it.HasFile}
	}
	return out, nil
}

// Calendar lists the monitored episodes airing and films released from
// start until end, in Sonarr and Radarr (whichever are on), in date order.
func (h *Hub) Calendar(ctx context.Context, start, end time.Time) ([]CalendarItem, error) {
	out := []CalendarItem{}
	for _, app := range []string{Sonarr, Radarr} {
		a, err := h.arr(ctx, app)
		if errors.Is(err, wiring.ErrDisabled) {
			continue
		}
		if err != nil {
			return nil, err
		}
		read := a.episodes
		if app == Radarr {
			read = a.films
		}
		items, err := read(ctx, start, end)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	sortCalendar(out)
	return out, nil
}

func sortCalendar(items []CalendarItem) {
	slices.SortStableFunc(items, func(a, b CalendarItem) int { return a.Date.Compare(b.Date) })
}

func calendarQuery(start, end time.Time) url.Values {
	return url.Values{"start": {start.UTC().Format(time.RFC3339)}, "end": {end.UTC().Format(time.RFC3339)},
		"includeSeries": {"true"}, "unmonitored": {"false"}}
}

// episodes reads Sonarr's calendar.
func (a arr) episodes(ctx context.Context, start, end time.Time) ([]CalendarItem, error) {
	var raw []struct {
		ID, SeriesID, SeasonNumber, EpisodeNumber int
		Title                                     string
		AirDateUtc                                time.Time
		HasFile                                   bool
		Series                                    struct{ Title string }
	}
	if err := a.get(ctx, "/calendar?"+calendarQuery(start, end).Encode(), &raw); err != nil {
		return nil, err
	}
	out := make([]CalendarItem, len(raw))
	for i, r := range raw {
		out[i] = CalendarItem{App: Sonarr, ID: r.SeriesID, Title: r.Series.Title, Release: "air", Date: r.AirDateUtc,
			Code: fmt.Sprintf("S%02dE%02d", r.SeasonNumber, r.EpisodeNumber), Episode: r.Title, EpisodeID: r.ID, HasFile: r.HasFile}
	}
	return out, nil
}

// films reads Radarr's calendar: a film once for each of its release dates
// in the range, as Radarr lists a film if any of them is.
func (a arr) films(ctx context.Context, start, end time.Time) ([]CalendarItem, error) {
	var raw []movie
	if err := a.get(ctx, "/calendar?"+calendarQuery(start, end).Encode(), &raw); err != nil {
		return nil, err
	}
	out := []CalendarItem{}
	for _, m := range raw {
		for _, r := range [][2]string{{"cinemas", m.InCinemas}, {"digital", m.DigitalRelease}, {"physical", m.PhysicalRelease}} {
			d, err := time.Parse(time.RFC3339, r[1])
			if err != nil || d.Before(start) || !d.Before(end) {
				continue // no such date, or not in the range
			}
			out = append(out, CalendarItem{App: Radarr, ID: m.ID, Title: m.title(), Release: r[0], Date: d, HasFile: m.HasFile})
		}
	}
	return out, nil
}
