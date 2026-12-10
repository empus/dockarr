package requests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/empus/dockarr/internal/wiring"
)

func fakeSeerr(t *testing.T) (*Client, *atomic.Int32, *[]string) {
	t.Helper()
	var titleReads atomic.Int32
	var posts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "k" {
			http.Error(w, `{"message":"no"}`, http.StatusForbidden)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/request":
			if r.URL.Query().Get("filter") != "pending" || r.URL.Query().Get("skip") != "20" {
				t.Errorf("query = %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"pageInfo":{"pages":2,"results":21},"results":[
{"id":7,"status":1,"is4k":false,"media":{"tmdbId":603,"mediaType":"movie","status":2},"seasons":[],"requestedBy":{"displayName":"Sam"},"createdAt":"2026-12-01T10:00:00.000Z"},
{"id":8,"status":2,"media":{"tmdbId":1399,"mediaType":"tv","status":3},"seasons":[{"seasonNumber":1},{"seasonNumber":2}],"requestedBy":{"displayName":"Alex"},"createdAt":"2026-12-02T10:00:00.000Z"},
{"id":9,"status":1,"media":{"tmdbId":5,"mediaType":"movie","status":1},"requestedBy":{"displayName":"Sam"},"createdAt":"2026-12-03T10:00:00.000Z"}]}`))
		case "GET /api/v1/request/count":
			w.Write([]byte(`{"pending":4,"approved":1}`))
		case "GET /api/v1/movie/603":
			titleReads.Add(1)
			w.Write([]byte(`{"title":"The Matrix","releaseDate":"1999-03-31","posterPath":"/m.jpg"}`))
		case "GET /api/v1/tv/1399":
			titleReads.Add(1)
			w.Write([]byte(`{"name":"Game of Thrones","firstAirDate":"2011-04-17","posterPath":"/g.jpg"}`))
		case "POST /api/v1/request/7/approve", "POST /api/v1/request/7/decline", "POST /api/v1/request/7/retry", "DELETE /api/v1/request/7":
			posts = append(posts, r.Method+" "+r.URL.Path)
			w.Write([]byte(`{}`))
		default:
			http.Error(w, `{"message":"Request not found."}`, http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	c := New(func(context.Context, string) (wiring.Access, error) {
		return wiring.Access{Base: srv.URL, Key: "k"}, nil
	})
	return c, &titleReads, &posts
}

func TestList(t *testing.T) {
	c, reads, _ := fakeSeerr(t)
	p, err := c.List(context.Background(), "pending", 2)
	if err != nil {
		t.Fatal(err)
	}
	if p.Pages != 2 || p.Total != 21 || p.Pending != 4 || len(p.Requests) != 3 {
		t.Fatalf("page = %+v", p)
	}
	m, tv, gone := p.Requests[0], p.Requests[1], p.Requests[2]
	if m.Title != "The Matrix" || m.Year != "1999" || m.Poster != "/m.jpg" || m.Status != "pending" || m.Media != "pending" || m.RequestedBy != "Sam" {
		t.Errorf("movie = %+v", m)
	}
	if tv.Title != "Game of Thrones" || tv.Year != "2011" || tv.Status != "approved" || tv.Media != "processing" || len(tv.Seasons) != 2 {
		t.Errorf("show = %+v", tv)
	}
	if gone.Title != "TMDB 5" || gone.Media != "unknown" || gone.Seasons == nil {
		t.Errorf("unreadable title = %+v", gone)
	}
	if _, err := c.List(context.Background(), "pending", 2); err != nil || reads.Load() != 2 {
		t.Errorf("titles read %d times, want 2 (cached): %v", reads.Load(), err)
	}
}

func TestDecide(t *testing.T) {
	c, _, posts := fakeSeerr(t)
	if err := c.Decide(context.Background(), 7, true); err != nil {
		t.Fatal(err)
	}
	if err := c.Decide(context.Background(), 7, false); err != nil {
		t.Fatal(err)
	}
	if len(*posts) != 2 || (*posts)[0] != "POST /api/v1/request/7/approve" || (*posts)[1] != "POST /api/v1/request/7/decline" {
		t.Errorf("posts = %v", *posts)
	}
	if err := c.Decide(context.Background(), 99, true); !errors.Is(err, ErrNotPending) {
		t.Errorf("unknown request: %v", err)
	}
}

func TestRetryAndDelete(t *testing.T) {
	c, _, posts := fakeSeerr(t)
	ctx := context.Background()
	if err := c.Retry(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if want := []string{"POST /api/v1/request/7/retry", "DELETE /api/v1/request/7"}; !slices.Equal(*posts, want) {
		t.Errorf("calls = %v", *posts)
	}
	if err := c.Retry(ctx, 99); !errors.Is(err, ErrNoRequest) {
		t.Errorf("unknown request: %v", err)
	}
}

func TestOff(t *testing.T) {
	c := New(func(context.Context, string) (wiring.Access, error) { return wiring.Access{}, wiring.ErrDisabled })
	if _, err := c.List(context.Background(), "all", 1); !errors.Is(err, wiring.ErrDisabled) {
		t.Errorf("err = %v", err)
	}
}
