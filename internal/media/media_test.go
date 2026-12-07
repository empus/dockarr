package media

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/plex"
	"github.com/empus/dockarr/internal/tautulli"
	"github.com/empus/dockarr/internal/wiring"
)

// fake serves canned JSON by request path (with its query, when that's
// listed), and 404 for anything else.
func fake(t *testing.T, routes map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.Path+"?"+r.URL.RawQuery]
		if !ok {
			body, ok = routes[r.URL.Path]
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func service(t *testing.T, plexSrv, sonarr, radarr, seerr, taut *httptest.Server) *Service {
	t.Helper()
	apps := map[string]*httptest.Server{"sonarr": sonarr, "radarr": radarr, "seerr": seerr}
	s := &Service{
		Locate: func(_ context.Context, id string) (wiring.Access, error) {
			if apps[id] == nil {
				return wiring.Access{}, wiring.ErrDisabled
			}
			return wiring.Access{Base: apps[id].URL, Key: "k"}, nil
		},
		Plex: func(context.Context) (*plex.PMS, error) {
			if plexSrv == nil {
				return nil, wiring.ErrDisabled
			}
			return &plex.PMS{HTTP: http.DefaultClient, URL: plexSrv.URL, Token: "t"}, nil
		},
		HTTP:  http.DefaultClient,
		cache: map[string]cachedDetails{},
	}
	if taut != nil {
		s.Tautulli = tautulli.New(func(context.Context) (string, string, error) { return taut.URL, "k", nil })
	}
	return s
}

const identity = `{"MediaContainer":{"machineIdentifier":"abc123"}}`

func TestLookupPlexMovie(t *testing.T) {
	plexSrv := fake(t, map[string]string{
		"/identity": identity,
		"/library/metadata/42": `{"MediaContainer":{"Metadata":[{"ratingKey":"42","type":"movie","title":"Oppenheimer",
			"year":2023,"summary":"The bomb.","duration":10800000,"contentRating":"R","thumb":"/library/metadata/42/thumb/1",
			"rating":9.3,"ratingImage":"rottentomatoes://image.rating.ripe","librarySectionTitle":"Movies","addedAt":1700000000,
			"Genre":[{"tag":"Drama"}],"Director":[{"tag":"Christopher Nolan"}],"Role":[{"tag":"Cillian Murphy"}],
			"guid":"plex://movie/5d776d1847dd6e001f6f2f11","Guid":[{"id":"imdb://tt15398776"},{"id":"tmdb://872585"}],
			"Rating":[{"image":"imdb://image.rating","value":8.3,"type":"audience"}],
			"Media":[{"videoResolution":"1080","videoCodec":"hevc","audioCodec":"eac3","audioChannels":6,"Part":[{"size":9400000000}]}]}]}}`,
	})
	radarr := fake(t, map[string]string{
		"/api/v3/movie?tmdbId=872585": `[{"id":7,"title":"Oppenheimer","tmdbId":872585,"titleSlug":"oppenheimer-872585",
			"monitored":true,"hasFile":true,"status":"released","qualityProfileId":4,
			"ratings":{"imdb":{"value":8.3},"rottenTomatoes":{"value":50}},
			"movieFile":{"size":9400000000,"releaseGroup":"FLUX","quality":{"quality":{"name":"Bluray-1080p"}}}}]`,
		"/api/v3/qualityprofile/4": `{"name":"Compact 1080p"}`,
		"/api/v3/history/movie":    `[{"date":"2024-03-14T10:00:00Z","eventType":"grabbed","sourceTitle":"Oppenheimer.2023.1080p","data":{"indexer":"NZBgeek"}}]`,
	})
	seerr := fake(t, map[string]string{
		"/api/v1/movie/872585": `{"mediaInfo":{"requests":[{"status":2,"createdAt":"2024-03-12T09:00:00Z","requestedBy":{"displayName":"sam"}}]}}`,
	})
	taut := fake(t, map[string]string{
		"/api/v2": `{"response":{"result":"success","data":{"recordsFiltered":3,"data":[
			{"friendly_name":"alex","play_duration":3600,"started":1710000000},
			{"friendly_name":"sam","play_duration":1800,"started":1710100000},
			{"friendly_name":"alex","play_duration":600,"started":1709000000}]}}}`,
	})
	d, err := service(t, plexSrv, nil, radarr, seerr, taut).Lookup(context.Background(), Ref{Plex: "42"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != "movie" || d.Title != "Oppenheimer" || d.Minutes != 180 || d.Rated != "R" {
		t.Errorf("basics: %+v", d)
	}
	want := map[string]string{
		"plex":   plexSrv.URL + "/web/index.html#!/server/abc123/details?key=%2Flibrary%2Fmetadata%2F42",
		"radarr": "/movie/oppenheimer-872585",
		"seerr":  "/movie/872585",
	}
	if len(d.Links) != len(want) {
		t.Errorf("links: %+v", d.Links)
	}
	for _, l := range d.Links {
		if want[l.App] != l.URL {
			t.Errorf("%s link = %q, want %q", l.App, l.URL, want[l.App])
		}
	}
	// Plex's Rotten Tomatoes score wins over Radarr's; Radarr adds IMDb.
	if got := ratings(d); got != "Rotten Tomatoes 93%, IMDb 8.3" {
		t.Errorf("ratings = %s", got)
	}
	if f := d.Plex.File; f == nil || f.Resolution != "1080p" || f.Video != "HEVC" || f.Audio != "EAC3 5.1" {
		t.Errorf("file: %+v", d.Plex.File)
	}
	if d.Plex.Plays != 3 || d.Plex.Seconds != 6000 || len(d.Plex.Watchers) != 2 || d.Plex.Watchers[0].Name != "alex" {
		t.Errorf("plays: %+v", d.Plex)
	}
	m := d.Movie
	if m == nil || m.Profile != "Compact 1080p" || m.File.Group != "FLUX" || m.Grabbed == nil || m.Grabbed.Indexer != "NZBgeek" {
		t.Errorf("radarr: %+v", m)
	}
	if d.Request == nil || d.Request.By != "sam" || d.Request.Status != "approved" {
		t.Errorf("request: %+v", d.Request)
	}
	if len(d.Errors) != 0 {
		t.Errorf("errors: %v", d.Errors)
	}
}

func TestLookupSonarrEpisode(t *testing.T) {
	sonarr := fake(t, map[string]string{
		"/api/v3/series/5": `{"id":5,"title":"Severance","year":2022,"network":"Apple TV+","status":"continuing",
			"tvdbId":371980,"tmdbId":95396,"titleSlug":"severance","monitored":true,"qualityProfileId":4,
			"statistics":{"sizeOnDisk":38200000000},
			"seasons":[{"seasonNumber":2,"monitored":true,"statistics":{"episodeFileCount":4,"episodeCount":10}},
			{"seasonNumber":0,"statistics":{"episodeFileCount":0,"episodeCount":2}},
			{"seasonNumber":1,"monitored":true,"statistics":{"episodeFileCount":9,"episodeCount":9}}]}`,
		"/api/v3/episode/77": `{"id":77,"seasonNumber":2,"episodeNumber":5,"title":"Trojan's Horse",
			"airDateUtc":"2025-02-14T02:00:00Z","hasFile":true,"episodeFileId":300}`,
		"/api/v3/episodefile/300":  `{"size":1500000000,"releaseGroup":"NTb","quality":{"quality":{"name":"WEBDL-1080p"}}}`,
		"/api/v3/qualityprofile/4": `{"name":"Compact 1080p"}`,
		"/api/v3/history/series": `[{"episodeId":76,"date":"2025-02-08T00:00:00Z","eventType":"grabbed"},
			{"episodeId":77,"date":"2025-02-15T00:00:00Z","eventType":"grabbed","data":{"indexer":"NZBgeek"}}]`,
	})
	plexSrv := fake(t, map[string]string{
		"/identity": identity,
		"/hubs/search": `{"MediaContainer":{"Hub":[{"Metadata":[
			{"ratingKey":"900","type":"show","title":"Severance","year":2022},
			{"ratingKey":"901","type":"show","title":"Severance","year":2022}]}]}}`,
		"/library/metadata/900": `{"MediaContainer":{"Metadata":[{"ratingKey":"900","type":"show","title":"Severance",
			"Guid":[{"id":"tvdb://1"}]}]}}`,
		"/library/metadata/901": `{"MediaContainer":{"Metadata":[{"ratingKey":"901","type":"show","title":"Severance",
			"leafCount":13,"Role":[{"tag":"Adam Scott"}],"Guid":[{"id":"tvdb://371980"}]}]}}`,
		"/library/metadata/901/children": `{"MediaContainer":{"Metadata":[{"ratingKey":"910","index":2}]}}`,
		"/library/metadata/910/children": `{"MediaContainer":{"Metadata":[{"ratingKey":"915","index":5,"addedAt":1739500000,
			"Media":[{"videoResolution":"1080","videoCodec":"h264","audioCodec":"eac3","audioChannels":6}]}]}}`,
	})
	d, err := service(t, plexSrv, sonarr, nil, nil, nil).Lookup(context.Background(),
		Ref{App: Sonarr, ID: 5, Episode: 77})
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != "episode" || d.Title != "Severance" || d.Subtitle != "S02E05 · Trojan's Horse" || d.Studio != "Apple TV+" {
		t.Errorf("basics: %+v", d)
	}
	s := d.Series
	if s == nil || len(s.Seasons) != 2 || s.Seasons[0].Number != 1 || s.Seasons[1].Have != 4 || s.Profile != "Compact 1080p" {
		t.Errorf("series: %+v", s)
	}
	e := d.Episode
	if e == nil || e.File == nil || e.File.Quality != "WEBDL-1080p" || e.File.Resolution != "1080p" || e.File.Size != 1500000000 {
		t.Errorf("episode file: %+v", e)
	}
	if e.Grabbed == nil || e.Grabbed.Indexer != "NZBgeek" {
		t.Errorf("grabbed: %+v", e.Grabbed)
	}
	if d.Plex == nil || d.Plex.Key != "915" || len(d.Cast) != 1 {
		t.Errorf("plex: %+v, cast %v", d.Plex, d.Cast)
	}
	links := map[string]string{}
	for _, l := range d.Links {
		links[l.App] = l.URL
	}
	if links["sonarr"] != "/series/severance" || !strings.HasSuffix(links["plex"], "%2Flibrary%2Fmetadata%2F915") {
		t.Errorf("links: %v", links)
	}
}

// A request no other app has yet is described by Seerr.
func TestLookupSeerrRequest(t *testing.T) {
	seerr := fake(t, map[string]string{
		"/api/v1/tv/95396": `{"name":"Severance","overview":"Work.","firstAirDate":"2022-02-17","episodeRunTime":[50],
			"posterPath":"/sev.jpg","voteAverage":8.4,"genres":[{"name":"Drama"}],"networks":[{"name":"Apple TV+"}],
			"externalIds":{"imdbId":"tt11280740","tvdbId":371980},"credits":{"cast":[{"name":"Adam Scott"}]},
			"mediaInfo":{"requests":[{"status":1,"createdAt":"2026-12-01T09:00:00Z","requestedBy":{"displayName":"sam"}}]}}`,
	})
	sonarr := fake(t, map[string]string{"/api/v3/series?tvdbId=371980": `[]`})
	d, err := service(t, nil, sonarr, nil, seerr, nil).Lookup(context.Background(), Ref{TMDB: 95396, Type: "tv"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != "show" || d.Title != "Severance" || d.Year != 2022 || d.Minutes != 50 || d.Studio != "Apple TV+" ||
		d.Poster != "https://image.tmdb.org/t/p/w342/sev.jpg" || len(d.Cast) != 1 || ratings(d) != "TMDB 8.4" {
		t.Errorf("basics: %+v", d)
	}
	if d.Request == nil || d.Request.By != "sam" || d.Request.Status != "pending" || d.Series != nil {
		t.Errorf("request %+v, series %+v", d.Request, d.Series)
	}
	if len(d.Links) != 1 || d.Links[0].URL != "/tv/95396" || len(d.Errors) != 0 {
		t.Errorf("links %+v, errors %v", d.Links, d.Errors)
	}
}

func TestLookupMissing(t *testing.T) {
	plexSrv := fake(t, map[string]string{})
	_, err := service(t, plexSrv, nil, nil, nil, nil).Lookup(context.Background(), Ref{Plex: "1"})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("missing Plex item: %v", err)
	}
	_, err = service(t, nil, nil, nil, nil, nil).Lookup(context.Background(), Ref{Plex: "1"})
	if !errors.Is(err, ErrNoPlex) {
		t.Errorf("no Plex: %v", err)
	}
	_, err = service(t, nil, nil, nil, nil, nil).Lookup(context.Background(), Ref{App: Radarr, ID: 3})
	if !errors.Is(err, wiring.ErrDisabled) {
		t.Errorf("Radarr off: %v", err)
	}
}

func ratings(d Details) string {
	var out []string
	for _, r := range d.Ratings {
		out = append(out, r.Source+" "+r.Value)
	}
	return strings.Join(out, ", ")
}
