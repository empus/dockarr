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

	huma.Register(s.api, huma.Operation{
		OperationID: "get-setup", Method: http.MethodGet, Path: "/api/setup", Tags: tags,
		Summary: "Setup wizard steps, progress and latest check results", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*setupOutput, error) {
		out := &setupOutput{}
		var err error
		out.Body.Steps, out.Body.Complete, err = s.Setup.Steps(ctx)
		out.Body.OS = s.Setup.OS()
		out.Body.Running = s.Setup.Running()
		return out, err
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "update-setup-step", Method: http.MethodPut, Path: "/api/setup/steps/{id}", Tags: tags,
		Summary: "Mark a step done (its latest checks must have no failures) or not done", Security: secured,
		DefaultStatus: http.StatusNoContent, Errors: []int{422},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id"`
		Body struct {
			Done bool `json:"done"`
		}
	}) (*struct{}, error) {
		return &struct{}{}, setupErr(s.Setup.SetDone(ctx, in.ID, in.Body.Done))
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "run-setup-action", Method: http.MethodPost, Path: "/api/setup/steps/{id}/{action}", Tags: tags,
		Summary:     "Run a step's checks (action \"check\") or one of its actions, then its checks",
		Description: "Actions: scratch/prepare, nas/mount, nas/prepare, nas/startup (macOS), vpn/deploy, vpn/killswitch, vpn/switch, downloads/deploy, downloads/syncport, apps/deploy, apps/moveshows, apps/movemovies, indexers/sync, plex/signin, plex/connect, livetv/deploy, livetv/register, domain/connect, domain/tunnel, domain/sync, requests/connect, notify/test, notify/seerr.",
		Security:    secured, DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
	}, func(ctx context.Context, in *struct {
		ID     string `path:"id"`
		Action string `path:"action"`
		Body   *setup.Input
	}) (*taskOutput, error) {
		var body setup.Input
		if in.Body != nil {
			body = *in.Body
		}
		run, err := s.Setup.Prepare(in.ID, in.Action, body)
		if err != nil {
			return nil, setupErr(err)
		}
		out := s.startTask("Setup: "+in.ID+" "+in.Action, run)
		s.Setup.SetTaskID(out.Body.TaskID)
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "get-vpn-status", Method: http.MethodGet, Path: "/api/setup/vpn", Tags: tags,
		Summary: "gluetun's state right now: tunnel, exit IP and forwarded port", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*vpnOutput, error) {
		return &vpnOutput{Body: s.Setup.VPN(ctx)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-nfs-exports", Method: http.MethodGet, Path: "/api/setup/nas/exports", Tags: tags,
		Summary: "List a NAS's NFS exports and the clients each one allows", Security: secured, Errors: []int{422, 502},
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
