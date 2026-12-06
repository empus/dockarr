package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/docker"
	"github.com/empus/dockarr/internal/stack"
)

// selfProject is dockarr's own compose project; dockarr won't stop itself.
const selfProject = "dockarr"

func (s *Server) registerActions() {
	tags := []string{"containers"}

	huma.Register(s.api, huma.Operation{
		OperationID: "container-action", Method: http.MethodPost, Path: "/api/containers/{id}/{action}", Tags: tags,
		Summary: "Start, stop or restart a container", Security: secured,
		DefaultStatus: http.StatusNoContent, Errors: []int{404, 409, 502},
	}, func(ctx context.Context, in *struct {
		ID     string `path:"id" doc:"Container ID or name"`
		Action string `path:"action" enum:"start,stop,restart"`
	}) (*struct{}, error) {
		c, err := s.Docker.Inspect(ctx, in.ID)
		if err != nil {
			return nil, huma.Error404NotFound("container not found", err)
		}
		if in.Action == "stop" && c.Project == selfProject {
			return nil, huma.Error409Conflict("dockarr can't stop itself; use docker compose on the host")
		}
		act := map[string]func(context.Context, string) error{
			"start": s.Docker.Start, "stop": s.Docker.Stop, "restart": s.Docker.Restart,
		}[in.Action]
		if err := act(ctx, c.ID); err != nil {
			return nil, huma.Error502BadGateway(in.Action+" failed", err)
		}
		return &struct{}{}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "container-update", Method: http.MethodPost, Path: "/api/containers/{id}/update", Tags: tags,
		Summary: "Pull the service's image and recreate it if the image changed (stack services only)", Security: secured,
		DefaultStatus: http.StatusAccepted, Errors: []int{404, 409, 422},
	}, func(ctx context.Context, in *struct {
		ID string `path:"id" doc:"Container ID or name"`
	}) (*taskOutput, error) {
		c, err := s.Docker.Inspect(ctx, in.ID)
		if err != nil {
			return nil, huma.Error404NotFound("container not found", err)
		}
		if !managed(c.Container) {
			return nil, huma.Error422UnprocessableEntity("only services dockarr deployed can be updated here")
		}
		run, err := s.Stack.PrepareUpdate(c.Service)
		if err != nil {
			return nil, stackErr(err)
		}
		return s.startTask("Update "+c.Service, run), nil
	})
}

func managed(c docker.Container) bool { return c.Project == stack.Project && c.Service != "" }
