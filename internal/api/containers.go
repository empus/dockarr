package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/docker"
	"github.com/empus/dockarr/internal/stack"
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

	register(s, viewer, huma.Operation{
		OperationID: "list-containers", Method: http.MethodGet, Path: "/api/containers", Tags: tags,
		Summary:     "List dockarr's containers",
		Description: "dockarr itself, the media stack's apps, and a Plex server on this machine. Other containers aren't listed.",
		Errors:      []int{502},
	}, func(ctx context.Context, _ *struct{}) (*containerListOutput, error) {
		items, err := s.Docker.List(ctx)
		if err != nil {
			return nil, huma.Error502BadGateway("docker unavailable", err)
		}
		out := &containerListOutput{}
		out.Body.Items = slices.DeleteFunc(items, func(c docker.Container) bool { return !stack.Ours(c) })
		return out, nil
	})

	register(s, viewer, huma.Operation{
		OperationID: "get-container", Method: http.MethodGet, Path: "/api/containers/{id}", Tags: tags,
		Summary: "Inspect one of dockarr's containers", Errors: []int{404},
	}, func(ctx context.Context, in *struct {
		ID string `path:"id" doc:"Container ID or name"`
	}) (*containerOutput, error) {
		d, err := s.inspect(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return &containerOutput{Body: d}, nil
	})

	register(s, viewer, huma.Operation{
		OperationID: "list-stats", Method: http.MethodGet, Path: "/api/stats", Tags: tags,
		Summary: "Latest resource sample for running containers",
	}, func(ctx context.Context, _ *struct{}) (*statsOutput, error) {
		out := &statsOutput{}
		out.Body.Items = s.Stats.Snapshot()
		if out.Body.Items == nil {
			out.Body.Items = []docker.Stats{}
		}
		return out, nil
	})
}

// inspect reads one of dockarr's containers; any other is not found, so
// dockarr never shows or acts on containers that aren't its business.
func (s *Server) inspect(ctx context.Context, id string) (docker.ContainerDetail, error) {
	d, err := s.Docker.Inspect(ctx, id)
	if err != nil {
		return d, huma.Error404NotFound("container not found", err)
	}
	if !stack.Ours(d.Container) {
		return docker.ContainerDetail{}, huma.Error404NotFound("container not found")
	}
	return d, nil
}
