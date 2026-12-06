package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/heal"
)

type healOutput struct {
	Body struct {
		Events  []heal.Event `json:"events" doc:"Newest first"`
		LastRun *time.Time   `json:"lastRun,omitempty" doc:"When the job last ran; absent before its first round"`
	}
}

func (s *Server) registerHeal() {
	huma.Register(s.api, huma.Operation{
		OperationID: "get-heal", Method: http.MethodGet, Path: "/api/heal", Tags: []string{"heal"},
		Summary: "What the self-heal job did recently, and what it couldn't fix", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*healOutput, error) {
		out := &healOutput{}
		out.Body.Events = []heal.Event{}
		if s.Heal != nil {
			var last time.Time
			out.Body.Events, last = s.Heal.Events()
			if !last.IsZero() {
				out.Body.LastRun = &last
			}
		}
		return out, nil
	})
}
