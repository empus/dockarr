package api

import (
	"context"
	"net/http"
	"runtime"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/docker"
	"github.com/empus/dockarr/internal/sysstat"
)

type systemOutput struct {
	Body struct {
		OS      string         `json:"os" enum:"linux,darwin" doc:"The platform dockarr runs on"`
		Machine sysstat.Sample `json:"machine" doc:"The whole machine dockarr runs on"`
		Docker  docker.Host    `json:"docker" doc:"Where the containers run; their CPU is a share of its cores"`
	}
}

// registerSystem adds the machine's CPU and memory use, so the apps' use
// can be read against it.
func (s *Server) registerSystem() {
	var sampler sysstat.Sampler
	huma.Register(s.api, huma.Operation{
		OperationID: "get-system", Method: http.MethodGet, Path: "/api/system", Tags: []string{"containers"},
		Summary: "The machine's CPU and memory use, and the Docker host's size", Security: secured, Errors: []int{502},
	}, func(ctx context.Context, _ *struct{}) (*systemOutput, error) {
		out := &systemOutput{}
		out.Body.OS = runtime.GOOS
		var err error
		if out.Body.Machine, err = sampler.Sample(ctx); err != nil {
			return nil, huma.Error502BadGateway(err.Error())
		}
		if out.Body.Docker, err = s.Docker.Host(ctx); err != nil {
			return nil, huma.Error502BadGateway(err.Error())
		}
		return out, nil
	})
}
