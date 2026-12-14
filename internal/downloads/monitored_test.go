package downloads

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/empus/dockarr/internal/wiring"
)

// Monitored lists only monitored titles, by sort title, with a show's
// episodes and a film's file counted the same way.
func TestMonitored(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sonarr/api/v3/series":
			io.WriteString(w, `[
				{"id":2,"title":"The Wire","sortTitle":"wire","monitored":true,"network":"HBO","status":"ended","statistics":{"episodeFileCount":40,"episodeCount":60,"sizeOnDisk":9}},
				{"id":3,"title":"Off","sortTitle":"off","monitored":false},
				{"id":1,"title":"Andor","sortTitle":"andor","monitored":true,"nextAiring":"2026-12-20T02:00:00Z","statistics":{"episodeFileCount":12,"episodeCount":12}}]`)
		case "/radarr/api/v3/movie":
			io.WriteString(w, `[{"id":9,"title":"Dune","sortTitle":"dune","monitored":true,"hasFile":true,"studio":"Legendary","sizeOnDisk":5}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	h := New(func(_ context.Context, app string) (wiring.Access, error) {
		return wiring.Access{Base: srv.URL + "/" + app, Key: "k"}, nil
	})
	shows, err := h.Monitored(context.Background(), Sonarr)
	if err != nil || len(shows) != 2 || shows[0].Title != "Andor" || shows[0].Next == "" || shows[1].Have != 40 || shows[1].Total != 60 || shows[1].Network != "HBO" {
		t.Fatalf("shows = %+v, %v", shows, err)
	}
	films, err := h.Monitored(context.Background(), Radarr)
	if err != nil || len(films) != 1 || films[0].Have != 1 || films[0].Total != 1 || films[0].Network != "Legendary" || films[0].Size != 5 {
		t.Fatalf("films = %+v, %v", films, err)
	}
}

// Unmonitor turns monitoring off through each app's editor, for that title only.
func TestUnmonitor(t *testing.T) {
	got := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got[r.Method+" "+r.URL.Path] = string(b)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	h := New(func(_ context.Context, app string) (wiring.Access, error) {
		return wiring.Access{Base: srv.URL + "/" + app, Key: "k"}, nil
	})
	if err := h.Unmonitor(context.Background(), Sonarr, 7); err != nil {
		t.Fatal(err)
	}
	if err := h.Unmonitor(context.Background(), Radarr, 9); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"PUT /sonarr/api/v3/series/editor": `{"monitored":false,"seriesIds":[7]}`,
		"PUT /radarr/api/v3/movie/editor":  `{"monitored":false,"movieIds":[9]}`,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q (got %v)", k, got[k], v, got)
		}
	}
}
