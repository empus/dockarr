package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/setup"
)

type storageOutput struct {
	Body setup.Storage
}

// registerStorage adds the disks' usage, read by the self-heal job, and
// freeing up space on the system disk.
func (s *Server) registerStorage() {
	register(s, viewer, huma.Operation{
		OperationID: "get-storage", Method: http.MethodGet, Path: "/api/storage", Tags: []string{"storage"},
		Summary: "How full the data share and scratch disk are, the share's history and when it's full",
	}, func(ctx context.Context, _ *struct{}) (*storageOutput, error) {
		st, err := s.Setup.Storage(ctx)
		if err != nil {
			return nil, err
		}
		return &storageOutput{Body: st}, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "free-space", Method: http.MethodPost, Path: "/api/storage/free-space", Tags: []string{"storage"},
		Summary:     "Remove old versions of the apps' images from the system disk",
		Description: "Keeps each app's running version, the one its last update rolls back to and a downloaded update; images a container uses and other software's are left alone.", DefaultStatus: http.StatusAccepted, Errors: []int{409},
	}, func(ctx context.Context, _ *struct{}) (*taskOutput, error) {
		run, err := s.Setup.PrepareFreeSpace()
		if err != nil {
			return nil, setupErr(err)
		}
		out := s.startTask("Free up space", run)
		s.Setup.SetTaskID(out.Body.TaskID)
		return out, nil
	})
}
