package downloads

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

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
