package downloads

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
)

// Watched is a show or film Sonarr or Radarr is monitoring.
type Watched struct {
	App     string `json:"app" enum:"sonarr,radarr"`
	ID      int    `json:"id" doc:"Its ID in Sonarr or Radarr"`
	Title   string `json:"title"`
	Year    int    `json:"year,omitempty"`
	Network string `json:"network,omitempty" doc:"A show's network or a film's studio"`
	Status  string `json:"status" doc:"e.g. continuing, ended, upcoming, announced, inCinemas, released"`
	Have    int    `json:"have" doc:"A show's monitored episodes with a file; 1 for a film that has one"`
	Total   int    `json:"total" doc:"A show's monitored episodes that have aired; 1 for a film"`
	Next    string `json:"next,omitempty" doc:"A show's next episode, RFC 3339"`
	Size    int64  `json:"size" doc:"On disk"`
}

// library is a show in Sonarr or a film in Radarr, as their lists give it.
type library struct {
	ID         int
	Title      string
	SortTitle  string
	Year       int
	Network    string
	Studio     string
	Status     string
	Monitored  bool
	HasFile    bool
	NextAiring string
	SizeOnDisk int64
	Statistics struct {
		EpisodeFileCount int
		EpisodeCount     int
		SizeOnDisk       int64
	}
}

// Monitored lists the shows (Sonarr) or films (Radarr) being monitored, by title.
func (h *Hub) Monitored(ctx context.Context, app string) ([]Watched, error) {
	a, err := h.arr(ctx, app)
	if err != nil {
		return nil, err
	}
	var raw []library
	path := "/series"
	if app == Radarr {
		path = "/movie"
	}
	if err := a.get(ctx, path, &raw); err != nil {
		return nil, err
	}
	slices.SortFunc(raw, func(x, y library) int {
		return strings.Compare(cmp.Or(x.SortTitle, strings.ToLower(x.Title)), cmp.Or(y.SortTitle, strings.ToLower(y.Title)))
	})
	out := []Watched{}
	for _, r := range raw {
		if !r.Monitored {
			continue
		}
		w := Watched{App: app, ID: r.ID, Title: r.Title, Year: r.Year, Network: r.Network, Status: r.Status,
			Have: r.Statistics.EpisodeFileCount, Total: r.Statistics.EpisodeCount, Next: r.NextAiring, Size: r.Statistics.SizeOnDisk}
		if app == Radarr {
			w.Network, w.Total, w.Size = r.Studio, 1, r.SizeOnDisk
			if w.Have = 0; r.HasFile {
				w.Have = 1
			}
		}
		out = append(out, w)
	}
	return out, nil
}

// Unmonitor tells Sonarr or Radarr to stop watching for a show or film. It
// stays in the library with its files, and monitoring it again in the app
// undoes this.
func (h *Hub) Unmonitor(ctx context.Context, app string, id int) error {
	a, err := h.arr(ctx, app)
	if err != nil {
		return err
	}
	if app == Radarr {
		return a.send(ctx, http.MethodPut, "/movie/editor", map[string]any{"movieIds": []int{id}, "monitored": false})
	}
	return a.send(ctx, http.MethodPut, "/series/editor", map[string]any{"seriesIds": []int{id}, "monitored": false})
}
