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

// registerStorage adds the data share's and scratch disk's usage, read by
// the self-heal job every minute.
func (s *Server) registerStorage() {
	huma.Register(s.api, huma.Operation{
		OperationID: "get-storage", Method: http.MethodGet, Path: "/api/storage", Tags: []string{"storage"},
		Summary: "How full the data share and scratch disk are, the share's history and when it's full", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*storageOutput, error) {
		st, err := s.Setup.Storage(ctx)
		if err != nil {
			return nil, err
		}
		return &storageOutput{Body: st}, nil
	})
}
