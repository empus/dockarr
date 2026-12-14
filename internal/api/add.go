package api

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/downloads"
)

type addedOutput struct {
	Body struct {
		ID int `json:"id" doc:"Its ID in Sonarr or Radarr"`
	}
}

type addOptions struct {
	Profiles []downloads.Profile `json:"profiles"`
	Default  int                 `json:"default" doc:"The profile dockarr set up, else the first; 0 when there are none"`
}

// registerAdd adds finding a show or film and adding it to Sonarr or Radarr,
// which then search for it.
func (s *Server) registerAdd() {
	tags := []string{"downloads"}
	errs := []int{404, 409, 422, 502}

	register(s, viewer, huma.Operation{
		OperationID: "lookup-titles", Method: http.MethodGet, Path: "/api/downloads/lookup", Tags: tags,
		Summary: "Find shows on TheTVDB (through Sonarr) or films on TMDB (through Radarr) to add", Errors: errs,
	}, func(ctx context.Context, in *struct {
		App  string `query:"app" enum:"sonarr,radarr" required:"true"`
		Term string `query:"term" required:"true" minLength:"1" maxLength:"200" doc:"A title, or tvdb:ID, tmdb:ID or imdb:ID"`
	}) (*struct{ Body []downloads.Found }, error) {
		found, err := s.Downloads.Lookup(ctx, in.App, in.Term)
		return &struct{ Body []downloads.Found }{found}, downloadsErr(err)
	})

	register(s, viewer, huma.Operation{
		OperationID: "list-profiles", Method: http.MethodGet, Path: "/api/downloads/profiles", Tags: tags,
		Summary: "Sonarr's or Radarr's quality profiles, for adding a show or film", Errors: errs,
	}, func(ctx context.Context, in *struct {
		App string `query:"app" enum:"sonarr,radarr" required:"true"`
	}) (*struct{ Body addOptions }, error) {
		profiles, err := s.Downloads.Profiles(ctx, in.App)
		if err != nil {
			return nil, downloadsErr(err)
		}
		out := addOptions{Profiles: profiles}
		name, err := s.Wirer.QualityProfile(ctx, in.App)
		if err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(profiles, func(p downloads.Profile) bool { return p.Name == name }); i >= 0 {
			out.Default = profiles[i].ID
		} else if len(profiles) > 0 {
			out.Default = profiles[0].ID
		}
		return &struct{ Body addOptions }{out}, nil
	})

	register(s, viewer, huma.Operation{
		OperationID: "list-monitored", Method: http.MethodGet, Path: "/api/downloads/monitored", Tags: tags,
		Summary: "The shows Sonarr or the films Radarr is monitoring, by title", Errors: errs,
	}, func(ctx context.Context, in *struct {
		App string `query:"app" enum:"sonarr,radarr" required:"true"`
	}) (*struct{ Body []downloads.Watched }, error) {
		list, err := s.Downloads.Monitored(ctx, in.App)
		return &struct{ Body []downloads.Watched }{list}, downloadsErr(err)
	})

	register(s, operator, huma.Operation{
		OperationID: "unmonitor-title", Method: http.MethodPost, Path: "/api/downloads/unmonitor", Tags: tags,
		Summary:     "Stop Sonarr or Radarr watching for a show or film",
		Description: "It stays in the library with its files.",
		Errors:      errs,
	}, func(ctx context.Context, in *struct {
		Body struct {
			App string `json:"app" enum:"sonarr,radarr"`
			ID  int    `json:"id" minimum:"1" doc:"Its ID in Sonarr or Radarr"`
		}
	}) (*struct{ Body struct{} }, error) {
		return &struct{ Body struct{} }{}, downloadsErr(s.Downloads.Unmonitor(ctx, in.Body.App, in.Body.ID))
	})

	register(s, operator, huma.Operation{
		OperationID: "add-title", Method: http.MethodPost, Path: "/api/downloads/add", Tags: tags,
		Summary:     "Add a show or film to Sonarr or Radarr, monitored, and search for it",
		Description: "It goes in the app's first library folder. 409 when it's already there.",
		Errors:      errs,
	}, func(ctx context.Context, in *struct {
		Body struct {
			App      string `json:"app" enum:"sonarr,radarr"`
			RemoteID int    `json:"remoteId" minimum:"1" doc:"The show's TVDB ID or the film's TMDB ID"`
			Profile  int    `json:"profile" minimum:"1" doc:"Quality profile ID"`
			Monitor  string `json:"monitor,omitempty" enum:"all,future,firstSeason,latestSeason" default:"all" doc:"Which of a show's episodes to get"`
		}
	}) (*addedOutput, error) {
		b := in.Body
		out := &addedOutput{}
		id, err := s.Downloads.Add(ctx, downloads.NewTitle{App: b.App, RemoteID: b.RemoteID, Profile: b.Profile, Monitor: b.Monitor})
		switch {
		case errors.Is(err, downloads.ErrAdded):
			return nil, huma.Error409Conflict(err.Error())
		case errors.Is(err, downloads.ErrNoProfile):
			return nil, huma.Error422UnprocessableEntity(err.Error())
		}
		out.Body.ID = id
		return out, downloadsErr(err)
	})
}
