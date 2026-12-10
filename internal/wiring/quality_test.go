package wiring

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeRadarr has four movies, by profile ID, and records and applies the
// editor's body.
type fakeRadarr struct {
	mu       sync.Mutex
	profiles []arrProfile
	movies   map[int]int
	moved    map[string]any
}

func (f *fakeRadarr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.Method + " " + r.URL.Path {
	case "GET /api/v3/movie":
		var movies []map[string]any
		for id, p := range f.movies {
			movies = append(movies, map[string]any{"id": id, "qualityProfileId": p})
		}
		json.NewEncoder(w).Encode(movies)
	case "GET /api/v3/qualityprofile":
		json.NewEncoder(w).Encode(f.profiles)
	case "PUT /api/v3/movie/editor":
		var body struct {
			MovieIDs  []int `json:"movieIds"`
			ProfileID int   `json:"qualityProfileId"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		f.moved = map[string]any{"movieIds": body.MovieIDs, "qualityProfileId": body.ProfileID}
		for _, id := range body.MovieIDs {
			f.movies[id] = body.ProfileID
		}
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestQualityProfile(t *testing.T) {
	d := &recDocker{}
	w, stk, _ := newTestWirer(t, d)
	ctx := context.Background()
	f := &fakeRadarr{profiles: []arrProfile{{1, "Any"}}, movies: map[int]int{1: 1, 2: 1, 3: 8}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	stk.UpdateService(ctx, "radarr", nil, map[string]string{"port_7878": port(srv)})
	r, _ := w.start(ctx, nil)
	var out bytes.Buffer

	// Until Recyclarr adds the profile, the check asks to deploy and
	// nothing moves.
	if c := r.checkQuality(ctx, "radarr"); c.Status != Warn || c.Fix != "deploy" {
		t.Errorf("without the profile: %+v", c)
	}
	if err := w.MoveLibrary(ctx, &out, "radarr"); err == nil || f.moved != nil {
		t.Errorf("moved without the profile: %v", err)
	}

	f.profiles = append(f.profiles, arrProfile{8, "Compact 1080p"})
	c := r.checkQuality(ctx, "radarr")
	if c.ID != "radarr.quality" || c.Status != Warn || c.Fix != "movemovies" || !strings.Contains(c.Detail, "2 of 3 movies use other profiles (Any 2)") {
		t.Errorf("check = %+v", c)
	}
	if err := w.MoveLibrary(ctx, &out, "radarr"); err != nil {
		t.Fatal(err)
	}
	if ids, _ := json.Marshal(f.moved["movieIds"]); string(ids) != "[1,2]" || f.moved["qualityProfileId"] != 8 {
		t.Errorf("moved %v", f.moved)
	}

	// The setting picks the profile; with Recyclarr off there's none.
	stk.UpdateService(ctx, "recyclarr", nil, map[string]string{"quality": "trash"})
	r, _ = w.start(ctx, nil)
	if got := r.profileName("radarr"); got != "HD Bluray + WEB" {
		t.Errorf("TRaSH profile = %q", got)
	}
	off := false
	stk.UpdateService(ctx, "recyclarr", &off, nil)
	r, _ = w.start(ctx, nil)
	if got := r.profileName("radarr"); got != "" {
		t.Errorf("with Recyclarr off, profile = %q", got)
	}
	if err := w.MoveLibrary(ctx, &out, "radarr"); err == nil {
		t.Error("moved with Recyclarr off")
	}
}

// Titles on the 4K or anime profile count as on the quality profile, and
// moving the library leaves them there, while that profile is on.
func TestQualityExtras(t *testing.T) {
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	f := &fakeRadarr{
		profiles: []arrProfile{{1, "Any"}, {8, "Compact 1080p"}, {9, "UHD Bluray + WEB"}, {10, "[Anime] Remux-1080p"}},
		movies:   map[int]int{1: 1, 2: 9, 3: 8, 4: 10},
	}
	srv := httptest.NewServer(f)
	defer srv.Close()
	stk.UpdateService(ctx, "radarr", nil, map[string]string{"port_7878": port(srv)})
	stk.UpdateService(ctx, "recyclarr", nil, map[string]string{"uhd": "true", "anime": "true"})
	r, _ := w.start(ctx, nil)
	var out bytes.Buffer

	if c := r.checkQuality(ctx, "radarr"); c.Status != Warn || !strings.Contains(c.Detail, "1 of 4 movies use other profiles (Any 1)") {
		t.Errorf("check = %+v", c)
	}
	if err := w.MoveLibrary(ctx, &out, "radarr"); err != nil {
		t.Fatal(err)
	}
	if ids, _ := json.Marshal(f.moved["movieIds"]); string(ids) != "[1]" || !strings.Contains(out.String(), "Those on UHD Bluray + WEB or [Anime] Remux-1080p stay there") {
		t.Errorf("moved %v\n%s", f.moved, out.String())
	}
	if c := r.checkQuality(ctx, "radarr"); c.Status != OK || c.Detail != "all 4 movies use Compact 1080p or UHD Bluray + WEB or [Anime] Remux-1080p" {
		t.Errorf("after the move: %+v", c)
	}

	// Off again, Recyclarr no longer manages the 4K profile, so its titles
	// count as on another profile.
	stk.UpdateService(ctx, "recyclarr", nil, map[string]string{"uhd": "false"})
	r, _ = w.start(ctx, nil)
	if c := r.checkQuality(ctx, "radarr"); c.Status != Warn || !strings.Contains(c.Detail, "1 of 4 movies use other profiles (UHD Bluray + WEB 1)") {
		t.Errorf("4K off: %+v", c)
	}
}

// Seerr requests anime series with the anime profile while it's on, else
// with the quality profile, and always in the TV folder. A pass run twice
// sends the same.
func TestSeerrAnime(t *testing.T) {
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	f := &fakeSeerr{got: map[string]any{}, ready: true, admin: true, anime: true}
	srv := httptest.NewServer(f)
	defer srv.Close()
	off := false
	stk.UpdateService(ctx, "radarr", &off, nil)
	stk.UpdateService(ctx, "seerr", nil, map[string]string{"port_5055": port(srv)})
	folders := func(_ context.Context, rel string) string { return strings.ToUpper(rel) }
	sonarr := func(anime string) (map[string]any, string) {
		t.Helper()
		stk.UpdateService(ctx, "recyclarr", nil, map[string]string{"anime": anime})
		r, err := w.start(ctx, folders)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		var bodies []string
		for range 2 {
			if err := r.wireSeerr(ctx, &out); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			b, _ := json.Marshal(f.got["POST /api/v1/settings/sonarr"])
			bodies = append(bodies, string(b))
		}
		if bodies[0] != bodies[1] {
			t.Errorf("anime %s: the second pass sent\n%s\nnot\n%s", anime, bodies[1], bodies[0])
		}
		return f.got["POST /api/v1/settings/sonarr"].(map[string]any), out.String()
	}
	check := func(name string, s map[string]any, profile float64) {
		t.Helper()
		if s["activeProfileId"] != 8.0 || s["activeAnimeProfileId"] != profile || s["activeAnimeDirectory"] != "/data/TV" || s["animeSeriesType"] != "anime" {
			t.Errorf("%s: Sonarr = %v", name, s)
		}
	}

	s, _ := sonarr("false")
	check("off", s, 8)
	s, out := sonarr("true")
	check("on", s, 9)
	if s["activeAnimeProfileName"] != "[Anime] Remux-1080p" || !strings.Contains(out, "profile Compact 1080p, anime [Anime] Remux-1080p") {
		t.Errorf("on: %v\n%s", s, out)
	}
	f.anime = false // not synced to Sonarr yet
	s, out = sonarr("true")
	check("on, not in Sonarr yet", s, 8)
	if !strings.Contains(out, "Sonarr has no [Anime] Remux-1080p profile yet") {
		t.Errorf("output: %s", out)
	}
}

// Recyclarr syncs on every pass, so a changed setting reaches the apps.
func TestSyncRecyclarr(t *testing.T) {
	d := &recDocker{}
	w, _, _ := newTestWirer(t, d)
	ctx := context.Background()
	r, _ := w.start(ctx, nil)
	var out bytes.Buffer
	for range 2 {
		if err := r.syncRecyclarr(ctx, &out); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(strings.Join(d.runs, "\n"), "exec recyclarr recyclarr sync"); n != 2 {
		t.Errorf("synced %d times, want 2", n)
	}
	if !strings.Contains(out.String(), "syncing Compact 1080p") {
		t.Errorf("output: %s", out.String())
	}
}

// Seerr requests with the quality profile; until the app has it, Seerr
// keeps the profile it has (not the app's first, usually Any).
func TestSeerrProfile(t *testing.T) {
	profiles := []arrProfile{{1, "Any"}, {4, "HD-1080p"}, {8, "Compact 1080p"}}
	have := []seerrArr{{ID: 0, Hostname: "radarr", ProfileID: 4}}
	for _, c := range []struct {
		profiles []arrProfile
		cur      int
		want     string
		ok       bool
	}{
		{profiles, 0, "Compact 1080p", true},
		{profiles[:2], 0, "HD-1080p", false}, // not added yet: keeps Seerr's
		{profiles[:2], -1, "Any", false},     // a new entry: the app's first
	} {
		if p, ok := seerrProfile(c.profiles, have, c.cur, "Compact 1080p"); p.Name != c.want || ok != c.ok {
			t.Errorf("%+v: got %s, %v", c, p.Name, ok)
		}
	}
}
