package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/setup"
)

type setupOutput struct {
	Body struct {
		Steps    []setup.Step   `json:"steps"`
		Complete bool           `json:"complete"`
		Running  *setup.Running `json:"running,omitempty" doc:"The setup task in progress, if any"`
		OS       string         `json:"os" doc:"Where the stack runs: linux, or darwin when dockarr runs natively on a Mac" enum:"linux,darwin"`
	}
}

type exportsOutput struct {
	Body struct {
		Exports []setup.Export `json:"exports"`
	}
}

func (s *Server) registerSetup() {
	tags := []string{"setup"}

	register(s, viewer, huma.Operation{
		OperationID: "get-setup", Method: http.MethodGet, Path: "/api/setup", Tags: tags,
		Summary: "Setup wizard steps, progress and latest check results",
	}, func(ctx context.Context, _ *struct{}) (*setupOutput, error) {
		out := &setupOutput{}
		var err error
		out.Body.Steps, out.Body.Complete, err = s.Setup.Steps(ctx)
		out.Body.OS = s.Setup.OS()
		out.Body.Running = s.Setup.Running()
		return out, err
	})

	register(s, admin, huma.Operation{
		OperationID: "update-setup-step", Method: http.MethodPut, Path: "/api/setup/steps/{id}", Tags: tags,
		Summary:       "Mark a step done (its latest checks must have no failures) or not done",
		DefaultStatus: http.StatusNoContent, Errors: []int{422},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id" pattern:"^[a-z][a-z0-9_]*$" maxLength:"64"`
		Body struct {
			Done bool `json:"done"`
		}
	}) (*struct{}, error) {
		return &struct{}{}, setupErr(s.Setup.SetDone(ctx, in.ID, in.Body.Done))
	})

	// Checks only read, so operators may run them; the actions change things.
	register(s, operator, huma.Operation{
		OperationID: "run-setup-check", Method: http.MethodPost, Path: "/api/setup/steps/{id}/check", Tags: tags,
		Summary:       "Run a step's checks",
		DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
	}, func(ctx context.Context, in *struct {
		ID string `path:"id" pattern:"^[a-z][a-z0-9_]*$" maxLength:"64"`
	}) (*taskOutput, error) {
		return s.runStep(in.ID, "check", nil)
	})

	register(s, admin, huma.Operation{
		OperationID: "run-setup-action", Method: http.MethodPost, Path: "/api/setup/steps/{id}/{action}", Tags: tags,
		Summary: "Run one of a step's actions, then its checks",
		Description: "Actions: host/freeports, host/rename, scratch/prepare, nas/mount, nas/prepare, nas/startup (macOS), vpn/deploy, vpn/killswitch, vpn/switch, " +
			"downloads/deploy, downloads/syncport, apps/deploy, apps/connect, apps/moveshows, apps/movemovies, indexers/sync, plex/signin, " +
			"plex/connect, livetv/deploy, livetv/register, domain/connect, domain/tunnel, domain/sync, requests/connect, " +
			"notify/test, notify/seerr. The action \"check\" is served by run-setup-check.",
		DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
	}, func(ctx context.Context, in *struct {
		ID     string `path:"id" pattern:"^[a-z][a-z0-9_]*$" maxLength:"64"`
		Action string `path:"action"`
		Body   *setup.Input
	}) (*taskOutput, error) {
		return s.runStep(in.ID, in.Action, in.Body)
	})

	register(s, viewer, huma.Operation{
		OperationID: "get-vpn-status", Method: http.MethodGet, Path: "/api/setup/vpn", Tags: tags,
		Summary: "gluetun's state right now: tunnel, exit IP and forwarded port",
	}, func(ctx context.Context, _ *struct{}) (*vpnOutput, error) {
		return &vpnOutput{Body: s.Setup.VPN(ctx)}, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "list-nfs-exports", Method: http.MethodGet, Path: "/api/setup/nas/exports", Tags: tags,
		Summary: "List a NAS's NFS exports and the clients each one allows", Errors: []int{422, 502},
	}, func(ctx context.Context, in *struct {
		Server string `query:"server" required:"true"`
	}) (*exportsOutput, error) {
		out := &exportsOutput{}
		var err error
		if out.Body.Exports, err = s.Setup.Exports(ctx, in.Server); err != nil {
			var ie *setup.InputError
			if errors.As(err, &ie) {
				return nil, setupErr(err)
			}
			return nil, huma.Error502BadGateway(err.Error())
		}
		return out, nil
	})
}

// runStep starts a setup step's action (or its checks) as a task.
func (s *Server) runStep(id, action string, in *setup.Input) (*taskOutput, error) {
	var body setup.Input
	if in != nil {
		body = *in
	}
	run, err := s.Setup.Prepare(id, action, body)
	if err != nil {
		return nil, setupErr(err)
	}
	out := s.startTask("Setup: "+id+" "+action, run)
	s.Setup.SetTaskID(out.Body.TaskID)
	return out, nil
}

type vpnOutput struct {
	Body setup.VPNStatus
}

func setupErr(err error) error {
	var ie *setup.InputError
	switch {
	case errors.As(err, &ie):
		return huma.Error422UnprocessableEntity(ie.Message)
	case errors.Is(err, setup.ErrBusy):
		return huma.Error409Conflict(err.Error())
	}
	return err
}
