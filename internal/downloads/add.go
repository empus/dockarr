package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// ErrAdded means the show or film is already in Sonarr or Radarr.
var ErrAdded = errors.New("it's already in your library")

// ErrNoProfile means the app has no quality profile with that ID.
var ErrNoProfile = errors.New("no such quality profile")

// Found is a show (from TheTVDB, through Sonarr) or a film (from TMDB,
// through Radarr) that can be added.
type Found struct {
	App      string `json:"app" enum:"sonarr,radarr"`
	RemoteID int    `json:"remoteId" doc:"The show's TVDB ID or the film's TMDB ID"`
	Title    string `json:"title"`
	Year     int    `json:"year,omitempty"`
	Overview string `json:"overview,omitempty"`
	Network  string `json:"network,omitempty" doc:"A show's network or a film's studio"`
	Poster   string `json:"poster,omitempty" doc:"Its poster on the internet"`
	Seasons  int    `json:"seasons,omitempty" doc:"A show's seasons, specials left out"`
	Status   string `json:"status,omitempty" doc:"e.g. continuing, ended, announced, released"`
	ID       int    `json:"id,omitempty" doc:"Its ID in Sonarr or Radarr, when it's already there"`
}

// Profile is a Sonarr or Radarr quality profile.
type Profile struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// NewTitle is a show or film to add and search for.
type NewTitle struct {
	App      string
	RemoteID int
	Profile  int
	// Monitor is which of a show's episodes to get: all, future,
	// firstSeason or latestSeason. Films ignore it.
	Monitor string
}

// lookedUp is the part of Sonarr's and Radarr's lookup dockarr reads.
type lookedUp struct {
	ID           int
	TvdbID       int
	TmdbID       int
	Title        string
	Year         int
	Overview     string
	Network      string
	Studio       string
	Status       string
	RemotePoster string
	Images       []struct{ CoverType, RemoteURL string }
	Seasons      []struct{ SeasonNumber int }
}

func (l lookedUp) found(app string) Found {
	f := Found{App: app, RemoteID: l.TvdbID, Title: l.Title, Year: l.Year, Overview: l.Overview,
		Network: l.Network, Poster: l.RemotePoster, Status: l.Status, ID: l.ID}
	if app == Radarr {
		f.RemoteID, f.Network = l.TmdbID, l.Studio
	}
	for _, i := range l.Images {
		if f.Poster == "" && i.CoverType == "poster" {
			f.Poster = i.RemoteURL
		}
	}
	for _, s := range l.Seasons {
		if s.SeasonNumber > 0 {
			f.Seasons++
		}
	}
	return f
}

// lookupPath is where an app searches TheTVDB or TMDB.
func lookupPath(app, term string) string {
	kind := "/series"
	if app == Radarr {
		kind = "/movie"
	}
	return kind + "/lookup?term=" + url.QueryEscape(term)
}

// Lookup searches TheTVDB (Sonarr) or TMDB (Radarr) for shows or films.
func (h *Hub) Lookup(ctx context.Context, app, term string) ([]Found, error) {
	a, err := h.arr(ctx, app)
	if err != nil {
		return nil, err
	}
	var raw []lookedUp
	if err := a.get(ctx, lookupPath(app, term), &raw); err != nil {
		return nil, err
	}
	out := []Found{}
	for _, l := range raw[:min(len(raw), 20)] {
		if f := l.found(app); f.RemoteID > 0 {
			out = append(out, f)
		}
	}
	return out, nil
}

// Profiles lists an app's quality profiles.
func (h *Hub) Profiles(ctx context.Context, app string) ([]Profile, error) {
	a, err := h.arr(ctx, app)
	if err != nil {
		return nil, err
	}
	out := []Profile{}
	return out, a.get(ctx, "/qualityprofile", &out)
}

// Add adds a show or film to Sonarr or Radarr, in its first library folder,
// monitored, and starts searching for it. It returns its ID there.
func (h *Hub) Add(ctx context.Context, t NewTitle) (int, error) {
	a, err := h.arr(ctx, t.App)
	if err != nil {
		return 0, err
	}
	var folders []struct{ Path string }
	if err := a.get(ctx, "/rootfolder", &folders); err != nil {
		return 0, err
	}
	if len(folders) == 0 {
		return 0, fmt.Errorf("%s has no library folder: finish its step in Settings first", appName(t.App))
	}
	profiles, err := h.Profiles(ctx, t.App)
	if err != nil {
		return 0, err
	}
	if !slices.ContainsFunc(profiles, func(p Profile) bool { return p.ID == t.Profile }) {
		return 0, fmt.Errorf("%s: %w (%d)", appName(t.App), ErrNoProfile, t.Profile)
	}

	// The lookup's own record, which the app expects back, with our choices.
	prefix := "tvdb:"
	if t.App == Radarr {
		prefix = "tmdb:"
	}
	var raw []json.RawMessage
	if err := a.get(ctx, lookupPath(t.App, prefix+strconv.Itoa(t.RemoteID)), &raw); err != nil {
		return 0, err
	}
	var item map[string]any
	for _, r := range raw {
		var l lookedUp
		if json.Unmarshal(r, &l) != nil || l.found(t.App).RemoteID != t.RemoteID {
			continue
		}
		if l.ID > 0 {
			return l.ID, ErrAdded
		}
		if err := json.Unmarshal(r, &item); err != nil {
			return 0, err
		}
		break
	}
	if item == nil {
		return 0, fmt.Errorf("%s can't find %s%d", appName(t.App), prefix, t.RemoteID)
	}
	item["qualityProfileId"], item["rootFolderPath"], item["monitored"] = t.Profile, folders[0].Path, true
	path := "/movie"
	if t.App == Sonarr {
		path = "/series"
		item["seasonFolder"] = true
		item["addOptions"] = map[string]any{"monitor": t.Monitor, "searchForMissingEpisodes": true}
	} else {
		item["minimumAvailability"] = "released"
		item["addOptions"] = map[string]any{"monitor": "movieOnly", "searchForMovie": true}
	}
	body, err := json.Marshal(item)
	if err != nil {
		return 0, err
	}
	var added struct{ ID int }
	if err := a.call(ctx, http.MethodPost, path, strings.NewReader(string(body)), &added); err != nil {
		return 0, err
	}
	return added.ID, nil
}
