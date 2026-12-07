package tautulli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseRange(t *testing.T) {
	now := time.Date(2026, 3, 10, 23, 30, 0, 0, time.UTC) // already the 11th in Tokyo
	tests := []struct {
		days             int
		start, end, tz   string
		from, to         string
		wantErr, wantAll bool
	}{
		{days: 7, from: "2026-03-04", to: "2026-03-10"},
		{days: 7, tz: "Asia/Tokyo", from: "2026-03-05", to: "2026-03-11"},
		{days: 0, wantAll: true, to: "2026-03-10"},
		{start: "2026-01-01", end: "2026-01-31", days: 7, from: "2026-01-01", to: "2026-01-31"},
		{start: "2026-02-01", from: "2026-02-01", to: "2026-03-10"},
		{start: "2026-02-01", end: "2026-01-01", wantErr: true},
		{start: "1 Feb", wantErr: true},
		{days: 7, tz: "Mars/Olympus", wantErr: true},
	}
	for _, tt := range tests {
		r, err := ParseRange(tt.days, tt.start, tt.end, tt.tz, now)
		if (err != nil) != tt.wantErr {
			t.Fatalf("%+v: err %v", tt, err)
		}
		if err != nil {
			continue
		}
		from, to := r.Dates()
		if r.All() != tt.wantAll || from != tt.from || to != tt.to {
			t.Errorf("%+v: got %q..%q all=%v", tt, from, to, r.All())
		}
	}
}

func TestSummarize(t *testing.T) {
	r, _ := ParseRange(7, "", "", "UTC", time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC))
	at := func(d, h int) Num { return Num(time.Date(2026, 3, d, h, 0, 0, 0, time.UTC).Unix()) }
	plays := []Play{
		{Started: at(10, 20), PlaySeconds: 3600, UserID: 1, User: "Ann", Platform: "Roku", MediaType: "movie", RatingKey: 5, Decision: "transcode"},
		{Started: at(10, 21), PlaySeconds: 1800, UserID: 1, User: "Ann", Platform: "Roku", MediaType: "episode", RatingKey: 6, Decision: "direct play"},
		{Started: at(4, 9), PlaySeconds: 600, UserID: 0, User: "Local", Platform: "Chrome", MediaType: "episode", RatingKey: 6, Decision: "copy"},
		{Started: at(3, 9), PlaySeconds: 600, UserID: 2, User: "Old", MediaType: "movie", RatingKey: 9}, // before the range
	}
	s := Summarize(plays, r, []User{{ID: 1, Thumb: "https://plex.tv/a.png"}, {ID: 0, Thumb: "interfaces/x.png"}})

	if s.Totals.Plays != 3 || s.Totals.Seconds != 6000 || s.Totals.Users != 2 || s.Totals.Titles != 2 || s.Totals.Transcodes != 1 {
		t.Errorf("totals = %+v", s.Totals)
	}
	if s.Granularity != "day" || len(s.Media.Categories) != 7 || s.Media.Categories[0] != "2026-03-04" {
		t.Errorf("categories = %s %v", s.Granularity, s.Media.Categories)
	}
	if len(s.Media.Series) != 2 || s.Media.Series[0].Key != "movie" || s.Media.Series[1].Values[0].Plays != 1 {
		t.Errorf("media = %+v", s.Media.Series)
	}
	if len(s.Streams.Series) != 3 || s.Streams.Series[2].Values[6].Seconds != 3600 {
		t.Errorf("streams = %+v", s.Streams.Series)
	}
	if s.Heatmap[time.Tuesday][20].Plays != 1 || s.Heatmap[time.Wednesday][9].Plays != 1 {
		t.Errorf("heatmap misses plays")
	}
	if len(s.Users) != 2 || s.Users[0].Name != "Ann" || s.Users[0].Thumb == "" || s.Users[1].Thumb != "" ||
		s.Users[0].Platform != "Roku" || s.Users[0].Titles != 2 || s.Users[0].Transcodes != 1 {
		t.Errorf("users = %+v", s.Users)
	}
	if s.Platforms[0].Name != "Roku" || s.Platforms[0].Plays != 2 {
		t.Errorf("platforms = %+v", s.Platforms)
	}
}

func TestGranularity(t *testing.T) {
	r, _ := ParseRange(0, "", "", "UTC", time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC))
	old := Play{Started: Num(time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC).Unix())}
	s := Summarize([]Play{old}, r, nil)
	if s.Granularity != "month" || s.From != "2024-01-03" || s.Media.Categories[0] != "2024-01-01" || len(s.Media.Categories) != 27 {
		t.Errorf("got %s from %s, %d periods from %s", s.Granularity, s.From, len(s.Media.Categories), s.Media.Categories[0])
	}
	r, _ = ParseRange(0, "2026-01-01", "2026-06-30", "UTC", time.Now())
	s = Summarize(nil, r, nil)
	if s.Granularity != "week" || s.Media.Categories[0] != "2025-12-29" { // the Monday
		t.Errorf("got %s from %s", s.Granularity, s.Media.Categories[0])
	}
}

func TestCall(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("X-Api-Key") != "k" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"response":{"result":"error","message":"Invalid apikey","data":{}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"response":{"result":"success","message":null,"data":{"stream_count":"2","sessions":[]}}}`))
	}))
	defer srv.Close()
	key := "k"
	c := New(func(context.Context) (string, string, error) { return srv.URL, key, nil })
	for range 2 {
		a, err := c.Activity(context.Background())
		if err != nil || a.Streams != 2 {
			t.Fatalf("activity = %+v, %v", a, err)
		}
	}
	if calls != 1 {
		t.Errorf("calls = %d, want the second answered from the cache", calls)
	}
	key = "wrong"
	var out json.RawMessage
	if err := c.Call(context.Background(), "get_users", nil, 0, &out); err == nil {
		t.Error("a refused key should fail")
	}
	key = ""
	if err := c.Call(context.Background(), "get_users", nil, 0, &out); err != ErrNoKey {
		t.Errorf("err = %v, want ErrNoKey", err)
	}
}

func TestBounds(t *testing.T) {
	today, _ := ParseRange(7, "", "", "UTC", time.Now())
	after, before := today.bounds(false)
	if want := today.To.AddDate(0, 0, 2).Format(day); after != today.From.Format(day) || before != want {
		t.Errorf("ending today: %s..%s, want the end padded to %s", after, before, want)
	}
	past, _ := ParseRange(0, "2026-01-01", "2026-01-31", "UTC", time.Now())
	if after, before := past.bounds(false); after != "2026-01-01" || before != "2026-02-01" {
		t.Errorf("past: %s..%s", after, before)
	}
	if after, before := past.bounds(true); after != "2025-12-31" || before != "2026-02-02" {
		t.Errorf("wide: %s..%s", after, before)
	}
}
