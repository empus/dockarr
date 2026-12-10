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
	register(s, viewer, huma.Operation{
		OperationID: "get-updates", Method: http.MethodGet, Path: "/api/updates", Tags: tags,
		Summary: "Newer versions of the apps, from the last check, and updates that can be rolled back",
	}, func(ctx context.Context, _ *struct{}) (*updatesOutput, error) {
		return &updatesOutput{Body: s.Setup.Updates(ctx)}, nil
	})

	register(s, operator, huma.Operation{
		OperationID: "check-updates", Method: http.MethodPost, Path: "/api/updates/check", Tags: tags,
		Summary: "Look for newer versions of the apps now (dockarr also does every 12 hours)",
	}, func(ctx context.Context, _ *struct{}) (*updatesOutput, error) {
		return &updatesOutput{Body: s.Setup.CheckUpdates(ctx)}, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "update-app", Method: http.MethodPost, Path: "/api/updates/{id}/update", Tags: tags,
		Summary:     "Update an app to the newer version the last check found",
		Description: "Its data is backed up first, so the update can be rolled back. Any other pending change to the app is applied with it.", DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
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

	register(s, admin, huma.Operation{
		OperationID: "update-all-apps", Method: http.MethodPost, Path: "/api/updates/all", Tags: tags,
		Summary: "Update every app the last check found newer",
		Description: "Downloads all the new images first while the apps keep running, then updates the apps one at a time " +
			"(the VPN first), backing each up and waiting for it to run again. Stops at the first that fails.",
		DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
	}, func(ctx context.Context, _ *struct{}) (*taskOutput, error) {
		run, err := s.Setup.PrepareUpdateAll()
		if err != nil {
			return nil, setupErr(err)
		}
		out := s.startTask("Update all apps", run)
		s.Setup.SetTaskID(out.Body.TaskID)
		return out, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "update-dockarr", Method: http.MethodPost, Path: "/api/updates/self", Tags: tags,
		Summary: "Update dockarr itself to the newer release the last check found",
		Description: "A helper container on the host pulls the release image, points deploy/.env at it and recreates " +
			"dockarr's container; the stack keeps running. Only for installs from the release images on Linux.", DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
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

	register(s, admin, huma.Operation{
		OperationID: "rollback-app", Method: http.MethodPost, Path: "/api/updates/{id}/rollback", Tags: tags,
		Summary:     "Undo an app's last update",
		Description: "Its data goes back to the backup taken just before the update (the current data is backed up first), and it returns to the version it had.", DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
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
