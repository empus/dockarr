package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/docker"
	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/stack"
)

// selfProject is dockarr's own compose project; dockarr won't stop itself.
const selfProject = "dockarr"

func (s *Server) registerActions() {
	tags := []string{"containers"}

	register(s, operator, huma.Operation{
		OperationID: "container-action", Method: http.MethodPost, Path: "/api/containers/{id}/{action}", Tags: tags,
		Summary:       "Start, stop or restart a container",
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
		if err := s.containerAction(ctx, c.Container, in.Action); errors.Is(err, stack.ErrBusy) {
			return nil, huma.Error409Conflict(err.Error())
		} else if err != nil {
			return nil, huma.Error502BadGateway(in.Action+" failed", err)
		}
		return &struct{}{}, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "container-update", Method: http.MethodPost, Path: "/api/containers/{id}/update", Tags: tags,
		Summary:       "Pull the service's image and recreate it if the image changed (stack services only)",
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

// containerAction starts, stops or restarts a container. A stack service
// that others share the network of (qBittorrent in gluetun's) is recreated
// with them, and qBittorrent's port is synced after it starts.
func (s *Server) containerAction(ctx context.Context, c docker.Container, action string) error {
	act := map[string]func(context.Context, string) error{
		"start": s.Docker.Start, "stop": s.Docker.Stop, "restart": s.Docker.Restart,
	}[action]
	starting := action != "stop" && managed(c)
	var err error
	if starting && s.Stack.HasSharers(c.Service) {
		// A restart would leave the services sharing its network with none,
		// so they're recreated together.
		err = s.recreate(ctx, c.Service)
	} else if err = act(ctx, c.ID); err != nil && starting {
		// Docker can't start a container whose network's owner was replaced;
		// recreating it joins the current one.
		err = s.recreate(ctx, c.Service)
	}
	if err != nil {
		return err
	}
	if starting && s.Setup != nil && setup.TouchesQbit([]string{c.Service}) {
		// Runs as a task, so its output and any failure show up there.
		s.startTask("Sync qBittorrent's port", s.Setup.SyncQbit)
	}
	return nil
}

// RestartApp restarts one of the stack's apps, by service ID, as the
// Restart button does.
func (s *Server) RestartApp(ctx context.Context, service string) error {
	list, err := s.Docker.List(ctx)
	if err != nil {
		return err
	}
	for _, c := range list {
		if c.Project == stack.Project && c.Service == service {
			return s.containerAction(ctx, c, "restart")
		}
	}
	return fmt.Errorf("%s isn't deployed", service)
}

// recreate recreates a stack service, with compose's last line on failure.
func (s *Server) recreate(ctx context.Context, service string) error {
	var out bytes.Buffer
	if err := s.Stack.Recreate(ctx, &out, service); err != nil {
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		return fmt.Errorf("%w: %s", err, lines[len(lines)-1])
	}
	return nil
}

func managed(c docker.Container) bool { return c.Project == stack.Project && c.Service != "" }
