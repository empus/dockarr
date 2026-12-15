package downloads

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/wiring"
)

// Upcoming reads Sonarr's calendar, soonest first.
func TestUpcoming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/calendar" || r.URL.Query().Get("includeSeries") != "true" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, `[
			{"seasonNumber":2,"episodeNumber":5,"title":"Later","airDateUtc":"2026-12-12T02:00:00Z","series":{"title":"B"}},
			{"seasonNumber":1,"episodeNumber":3,"title":"Sooner","airDateUtc":"2026-12-11T02:00:00Z","hasFile":true,"series":{"title":"A"}}]`)
	}))
	defer srv.Close()
	h := New(func(context.Context, string) (wiring.Access, error) {
		return wiring.Access{Base: srv.URL, Key: "k"}, nil
	})
	eps, err := h.Upcoming(context.Background(), 2)
	if err != nil || len(eps) != 2 || eps[0].Code != "S01E03" || eps[0].Series != "A" || !eps[0].HasFile || eps[1].Title != "Later" {
		t.Fatalf("Upcoming = %+v, %v", eps, err)
	}
}

// Calendar merges Sonarr's episodes and Radarr's films in date order, a
// film once per release date in the range, and skips an app that's off.
func TestCalendar(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sonarr/api/v3/calendar":
			io.WriteString(w, `[{"id":70,"seriesId":7,"seasonNumber":1,"episodeNumber":2,"title":"Two","airDateUtc":"2026-12-12T02:00:00Z","series":{"title":"Show"}}]`)
		case "/radarr/api/v3/calendar":
			io.WriteString(w, `[{"id":9,"title":"Film","year":2026,"hasFile":true,
				"inCinemas":"2026-10-01T00:00:00Z","digitalRelease":"2026-12-11T00:00:00Z","physicalRelease":"2026-12-13T00:00:00Z"}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	start, end := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	h := New(func(_ context.Context, app string) (wiring.Access, error) {
		return wiring.Access{Base: srv.URL + "/" + app, Key: "k"}, nil
	})
	items, err := h.Calendar(context.Background(), start, end)
	if err != nil || len(items) != 3 {
		t.Fatalf("Calendar = %+v, %v", items, err)
	}
	if got := []string{items[0].Release, items[1].Release, items[2].Release}; got[0] != "digital" || got[1] != "air" || got[2] != "physical" {
		t.Fatalf("releases in order = %v", got)
	}
	if e := items[1]; e.App != Sonarr || e.ID != 7 || e.Title != "Show" || e.Code != "S01E02" || e.Episode != "Two" || e.EpisodeID != 70 {
		t.Fatalf("episode = %+v", e)
	}
	if f := items[0]; f.App != Radarr || f.ID != 9 || f.Title != "Film (2026)" || !f.HasFile {
		t.Fatalf("film = %+v", f)
	}

	h = New(func(_ context.Context, app string) (wiring.Access, error) {
		if app == Radarr {
			return wiring.Access{}, wiring.ErrDisabled
		}
		return wiring.Access{Base: srv.URL + "/" + app, Key: "k"}, nil
	})
	if items, err := h.Calendar(context.Background(), start, end); err != nil || len(items) != 1 {
		t.Fatalf("Calendar with Radarr off = %+v, %v", items, err)
	}
}
