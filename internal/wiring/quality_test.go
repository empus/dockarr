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

// fakeRadarr has three movies, two on Any, and records the editor's body.
type fakeRadarr struct {
	mu       sync.Mutex
	profiles []arrProfile
	moved    map[string]any
}

func (f *fakeRadarr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.Method + " " + r.URL.Path {
	case "GET /api/v3/movie":
		json.NewEncoder(w).Encode([]map[string]any{{"id": 1, "qualityProfileId": 1}, {"id": 2, "qualityProfileId": 1}, {"id": 3, "qualityProfileId": 8}})
	case "GET /api/v3/qualityprofile":
		json.NewEncoder(w).Encode(f.profiles)
	case "PUT /api/v3/movie/editor":
		json.NewDecoder(r.Body).Decode(&f.moved)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestQualityProfile(t *testing.T) {
	d := &recDocker{}
	w, stk, _ := newTestWirer(t, d)
	ctx := context.Background()
	f := &fakeRadarr{profiles: []arrProfile{{1, "Any"}}}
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
	if ids, _ := json.Marshal(f.moved["movieIds"]); string(ids) != "[1,2]" || f.moved["qualityProfileId"] != 8.0 {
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
