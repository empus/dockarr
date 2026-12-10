package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/media"
	"github.com/empus/dockarr/internal/wiring"
)

// registerMedia adds the details panel's data: what Plex, Tautulli, Sonarr
// or Radarr, and Seerr know about one item, and its poster.
func (s *Server) registerMedia() {
	register(s, viewer, huma.Operation{
		OperationID: "get-media", Method: http.MethodGet, Path: "/api/media", Tags: []string{"media"},
		Summary: "What every app knows about one film, show, episode or other item",
		Description: "Name the item by its Plex rating key, by its series' or film's ID in Sonarr or Radarr " +
			"(with an episode's ID in Sonarr), or by its TMDB ID and type, as Seerr knows it. " +
			"The other apps are found through its TVDB, TMDB or IMDb ID. " +
			"Cached for two minutes.", Errors: []int{404, 422, 502},
	}, func(ctx context.Context, in *struct {
		Plex    string `query:"plex" pattern:"^\\d*$" maxLength:"12" doc:"A Plex rating key"`
		App     string `query:"app" enum:"sonarr,radarr," doc:"The app that names the item by id"`
		ID      int    `query:"id" minimum:"0" doc:"The series' or film's ID in the app"`
		Episode int    `query:"episode" minimum:"0" doc:"An episode's ID in Sonarr"`
		TMDB    int    `query:"tmdb" minimum:"0" doc:"The film's or show's TMDB ID"`
		Type    string `query:"type" enum:"movie,tv," doc:"With tmdb: a film or a show"`
	}) (*struct{ Body media.Details }, error) {
		named := 0
		for _, ok := range []bool{in.Plex != "", in.App != "" && in.ID > 0, in.TMDB > 0 && in.Type != ""} {
			if ok {
				named++
			}
		}
		if named != 1 || (in.Episode > 0 && in.App != media.Sonarr) {
			return nil, huma.Error422UnprocessableEntity("give plex, app and id (and episode only for Sonarr), or tmdb and type")
		}
		d, err := s.media.Lookup(ctx, media.Ref{Plex: in.Plex, App: in.App, ID: in.ID, Episode: in.Episode, TMDB: in.TMDB, Type: in.Type})
		return &struct{ Body media.Details }{d}, mediaErr(err)
	})

	s.mux.Handle("GET /api/media/poster", s.requireRole(viewer, s.mediaPoster))
}

func mediaErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, media.ErrNoPlex):
		return huma.Error404NotFound(err.Error())
	case errors.Is(err, wiring.ErrDisabled):
		return huma.Error404NotFound(err.Error() + " (Settings → Services)")
	case errors.Is(err, media.ErrNotFound):
		return huma.Error404NotFound("It isn't there any more")
	}
	return huma.Error502BadGateway(err.Error())
}

// mediaPoster serves a poster from Plex (plex, a library image path) or
// from Sonarr or Radarr (app and id), so the browser needs no token or key.
// size=small asks for a thumbnail.
func (s *Server) mediaPoster(w http.ResponseWriter, r *http.Request) {
	in := r.URL.Query()
	path, app := in.Get("plex"), in.Get("app")
	id, err := strconv.Atoi(in.Get("id"))
	ok := plexImage.MatchString(path) && app == "" ||
		path == "" && (app == media.Sonarr || app == media.Radarr) && err == nil && id > 0
	if !ok {
		http.Error(w, "give plex (a Plex /library/ path), or app (sonarr or radarr) and id", http.StatusUnprocessableEntity)
		return
	}
	data, kind, err := s.media.Poster(r.Context(), path, app, id, in.Get("size") == "small")
	if err != nil {
		http.Error(w, "poster unavailable", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}
