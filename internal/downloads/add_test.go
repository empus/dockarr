package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/empus/dockarr/internal/wiring"
)

// Lookup returns shows with their TVDB ID, poster and seasons (specials
// left out), and whether they're already in Sonarr.
func TestLookup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sonarr/api/v3/series/lookup" || r.URL.Query().Get("term") != "the bear" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, `[
			{"title":"The Bear","year":2022,"tvdbId":403245,"network":"FX","status":"continuing",
			 "images":[{"coverType":"banner","remoteUrl":"b"},{"coverType":"poster","remoteUrl":"p"}],
			 "seasons":[{"seasonNumber":0},{"seasonNumber":1},{"seasonNumber":2}]},
			{"title":"Owned","tvdbId":7,"id":12},
			{"title":"No TVDB"}]`)
	}))
	defer srv.Close()
	h := New(func(_ context.Context, app string) (wiring.Access, error) {
		return wiring.Access{Base: srv.URL + "/" + app, Key: "k"}, nil
	})
	got, err := h.Lookup(context.Background(), Sonarr, "the bear")
	if err != nil || len(got) != 2 {
		t.Fatalf("Lookup = %+v, %v", got, err)
	}
	if b := got[0]; b.RemoteID != 403245 || b.Poster != "p" || b.Seasons != 2 || b.Network != "FX" || b.ID != 0 {
		t.Fatalf("The Bear = %+v", b)
	}
	if got[1].ID != 12 {
		t.Fatalf("owned show = %+v", got[1])
	}
}

// Add sends the lookup's record back with the profile, the first library
// folder, monitoring and a search, and refuses what's already there.
func TestAdd(t *testing.T) {
	var sent map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/radarr/api/v3/rootfolder":
			io.WriteString(w, `[{"path":"/data/movies"},{"path":"/data/other"}]`)
		case "/radarr/api/v3/qualityprofile":
			io.WriteString(w, `[{"id":4,"name":"HD Bluray + WEB"}]`)
		case "/radarr/api/v3/movie/lookup":
			if r.URL.Query().Get("term") == "tmdb:2" {
				io.WriteString(w, `[{"title":"Had","tmdbId":2,"id":31}]`)
				return
			}
			io.WriteString(w, `[{"title":"Other","tmdbId":5},{"title":"Dune","tmdbId":438631,"titleSlug":"dune-438631"}]`)
		case "/radarr/api/v3/movie":
			if r.Method != http.MethodPost {
				http.Error(w, "method", http.StatusMethodNotAllowed)
				return
			}
			json.NewDecoder(r.Body).Decode(&sent)
			io.WriteString(w, `{"id":77}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	h := New(func(_ context.Context, app string) (wiring.Access, error) {
		return wiring.Access{Base: srv.URL + "/" + app, Key: "k"}, nil
	})
	ctx := context.Background()

	id, err := h.Add(ctx, NewTitle{App: Radarr, RemoteID: 438631, Profile: 4})
	if err != nil || id != 77 {
		t.Fatalf("Add = %d, %v", id, err)
	}
	opts, _ := sent["addOptions"].(map[string]any)
	if sent["title"] != "Dune" || sent["titleSlug"] != "dune-438631" || sent["qualityProfileId"] != 4.0 ||
		sent["rootFolderPath"] != "/data/movies" || sent["monitored"] != true || opts["searchForMovie"] != true {
		t.Fatalf("sent %v", sent)
	}

	if id, err := h.Add(ctx, NewTitle{App: Radarr, RemoteID: 2, Profile: 4}); !errors.Is(err, ErrAdded) || id != 31 {
		t.Fatalf("Add of a film already there = %d, %v", id, err)
	}
	if _, err := h.Add(ctx, NewTitle{App: Radarr, RemoteID: 438631, Profile: 9}); !errors.Is(err, ErrNoProfile) {
		t.Fatalf("Add with an unknown profile = %v", err)
	}
}
