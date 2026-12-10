package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/setup"
)

type updatesOutput struct {
	Body setup.Updates
}

func (s *Server) registerUpdates() {
	tags := []string{"updates"}
	huma.Register(s.api, huma.Operation{
		OperationID: "get-updates", Method: http.MethodGet, Path: "/api/updates", Tags: tags,
		Summary: "Newer versions of the apps, from the last check, and updates that can be rolled back", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*updatesOutput, error) {
		return &updatesOutput{Body: s.Setup.Updates(ctx)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "check-updates", Method: http.MethodPost, Path: "/api/updates/check", Tags: tags,
		Summary: "Look for newer versions of the apps now (dockarr also does every 12 hours)", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*updatesOutput, error) {
		return &updatesOutput{Body: s.Setup.CheckUpdates(ctx)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "update-app", Method: http.MethodPost, Path: "/api/updates/{id}/update", Tags: tags,
		Summary:     "Update an app to the newer version the last check found",
		Description: "Its data is backed up first, so the update can be rolled back. Any other pending change to the app is applied with it.",
		Security:    secured, DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id" pattern:"^[a-z][a-z0-9_]*$" maxLength:"64"`
		Body struct {
			Tag string `json:"tag" maxLength:"128" doc:"The tag the check found"`
		}
	}) (*taskOutput, error) {
		run, err := s.Setup.PrepareUpdate(in.ID, in.Body.Tag)
		if err != nil {
			return nil, setupErr(err)
		}
		out := s.startTask("Update "+in.ID, run)
		s.Setup.SetTaskID(out.Body.TaskID)
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "update-dockarr", Method: http.MethodPost, Path: "/api/updates/self", Tags: tags,
		Summary: "Update dockarr itself to the newer release the last check found",
		Description: "A helper container on the host pulls the release image, points deploy/.env at it and recreates " +
			"dockarr's container; the stack keeps running. Only for installs from the release images on Linux.",
		Security: secured, DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
	}, func(ctx context.Context, in *struct {
		Body struct {
			Tag string `json:"tag" pattern:"^v[0-9]+\\.[0-9]+\\.[0-9]+$" maxLength:"32" doc:"The release the check found"`
		}
	}) (*taskOutput, error) {
		run, err := s.Setup.PrepareSelfUpdate(in.Body.Tag)
		if err != nil {
			return nil, setupErr(err)
		}
		out := s.startTask("Update dockarr", run)
		s.Setup.SetTaskID(out.Body.TaskID)
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "rollback-app", Method: http.MethodPost, Path: "/api/updates/{id}/rollback", Tags: tags,
		Summary:     "Undo an app's last update",
		Description: "Its data goes back to the backup taken just before the update (the current data is backed up first), and it returns to the version it had.",
		Security:    secured, DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
	}, func(ctx context.Context, in *struct {
		ID string `path:"id" pattern:"^[a-z][a-z0-9_]*$" maxLength:"64"`
	}) (*taskOutput, error) {
		run, err := s.Setup.PrepareRollback(in.ID)
		if err != nil {
			return nil, setupErr(err)
		}
		out := s.startTask("Roll back "+in.ID, run)
		s.Setup.SetTaskID(out.Body.TaskID)
		return out, nil
	})
}
