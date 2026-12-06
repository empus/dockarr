package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/stack"
)

type domainStateOutput struct {
	Body setup.DomainState
}

type tunnelOutput struct {
	Body setup.TunnelState
}

// AppRoute is an app's address on the domain.
type AppRoute struct {
	ID     string `json:"id" doc:"Service ID, or dockarr"`
	URL    string `json:"url" doc:"e.g. https://sonarr.example.com"`
	Public bool   `json:"public" doc:"Published to the internet through the Cloudflare tunnel"`
}

type routesOutput struct {
	Body []AppRoute
}

// registerDomain adds the Domain step's record list, the tunnel's live
// status and the apps' addresses on the domain.
func (s *Server) registerDomain() {
	huma.Register(s.api, huma.Operation{
		OperationID: "get-domain-records", Method: http.MethodGet, Path: "/api/setup/domain", Tags: []string{"Setup"},
		Summary: "Each app's name on the domain: the record it needs and any records in its way", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*domainStateOutput, error) {
		st, err := s.Setup.DomainRecords(ctx)
		if err != nil {
			return nil, err
		}
		return &domainStateOutput{Body: st}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "get-tunnel", Method: http.MethodGet, Path: "/api/tunnel", Tags: []string{"Setup"},
		Summary: "The Cloudflare tunnel's live status and the addresses it publishes", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*tunnelOutput, error) {
		st, err := s.Setup.TunnelStatus(ctx)
		if err != nil {
			return nil, err
		}
		return &tunnelOutput{Body: st}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-routes", Method: http.MethodGet, Path: "/api/routes", Tags: []string{"stack"},
		Summary: "The apps' addresses on the domain: on the LAN through Traefik, and public ones through the tunnel", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*routesOutput, error) {
		cfg, err := s.Stack.Config(ctx)
		if err != nil {
			return nil, err
		}
		traefik := cfg.Services["traefik"] != nil && cfg.Services["traefik"].Enabled
		out := []AppRoute{}
		for _, r := range stack.Routes(s.Stack.Catalog(), cfg, s.Stack.Paths()) {
			if r.Public || traefik {
				out = append(out, AppRoute{ID: r.ID, URL: "https://" + r.Host, Public: r.Public})
			}
		}
		return &routesOutput{Body: out}, nil
	})
}
