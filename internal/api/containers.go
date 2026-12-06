package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/docker"
)

type containerListOutput struct {
	Body struct {
		Items []docker.Container `json:"items"`
	}
}

type containerOutput struct {
	Body docker.ContainerDetail
}

type statsOutput struct {
	Body struct {
		Items []docker.Stats `json:"items"`
	}
}

func (s *Server) registerContainers() {
	tags := []string{"containers"}

	huma.Register(s.api, huma.Operation{
		OperationID: "list-containers", Method: http.MethodGet, Path: "/api/containers", Tags: tags,
		Summary: "List all containers", Security: secured, Errors: []int{502},
	}, func(ctx context.Context, _ *struct{}) (*containerListOutput, error) {
		items, err := s.Docker.List(ctx)
		if err != nil {
			return nil, huma.Error502BadGateway("docker unavailable", err)
		}
		out := &containerListOutput{}
		out.Body.Items = items
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "get-container", Method: http.MethodGet, Path: "/api/containers/{id}", Tags: tags,
		Summary: "Inspect one container", Security: secured, Errors: []int{404},
	}, func(ctx context.Context, in *struct {
		ID string `path:"id" doc:"Container ID or name"`
	}) (*containerOutput, error) {
		d, err := s.Docker.Inspect(ctx, in.ID)
		if err != nil {
			return nil, huma.Error404NotFound("container not found", err)
		}
		return &containerOutput{Body: d}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-stats", Method: http.MethodGet, Path: "/api/stats", Tags: tags,
		Summary: "Latest resource sample for running containers", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*statsOutput, error) {
		out := &statsOutput{}
		out.Body.Items = s.Stats.Snapshot()
		if out.Body.Items == nil {
			out.Body.Items = []docker.Stats{}
		}
		return out, nil
	})
}
