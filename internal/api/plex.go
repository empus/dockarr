package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/setup"
)

type plexStateOutput struct {
	Body setup.PlexState
}

type plexPinOutput struct {
	Body struct {
		ID  int    `json:"id" doc:"Pass it to the plex step's signin action"`
		URL string `json:"url" doc:"Where you approve the sign-in, at plex.tv"`
	}
}

// registerPlex adds the Plex step's sign-in and server list. The Plex token
// never leaves dockarr.
func (s *Server) registerPlex() {
	tags := []string{"Setup"}
	huma.Register(s.api, huma.Operation{
		OperationID: "get-plex", Method: http.MethodGet, Path: "/api/setup/plex", Tags: tags,
		Summary: "The signed-in Plex account, its servers and the one in use", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*plexStateOutput, error) {
		st, err := s.Setup.Plex(ctx)
		if err != nil {
			return nil, err
		}
		return &plexStateOutput{Body: st}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "start-plex-signin", Method: http.MethodPost, Path: "/api/setup/plex/pin", Tags: tags,
		Summary: "Start a Plex sign-in: open the URL, then run the plex step's signin action with the ID", Security: secured, Errors: []int{502},
	}, func(ctx context.Context, _ *struct{}) (*plexPinOutput, error) {
		out := &plexPinOutput{}
		var err error
		if out.Body.ID, out.Body.URL, err = s.Setup.PlexPIN(ctx); err != nil {
			return nil, huma.Error502BadGateway(err.Error())
		}
		return out, nil
	})
}
