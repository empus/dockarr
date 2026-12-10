package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/wiring"
)

// SettingView is a setting with its current value. Secret values are never
// returned; isSet says whether one is stored.
type SettingView struct {
	catalog.Setting
	Value string `json:"value"`
	IsSet bool   `json:"isSet" doc:"A value is saved (always reported for secrets, whose value is never returned)"`
}

// ServiceView is a catalog service with its desired state.
type ServiceView struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Category    string        `json:"category"`
	Image       string        `json:"image" doc:"Image with tag"`
	Default     bool          `json:"default"`
	Requires    []string      `json:"requires"`
	Network     string        `json:"network,omitempty" doc:"Service whose network it shares now, e.g. gluetun while routed through the VPN"`
	VPN         string        `json:"vpn,omitempty" doc:"VPN service it can be routed through, with its vpn setting"`
	WebPort     int           `json:"webPort,omitempty"`
	Notes       string        `json:"notes,omitempty"`
	Enabled     bool          `json:"enabled"`
	Settings    []SettingView `json:"settings"`
}

// ComposeStatus says whether dockarr can run docker compose.
type ComposeStatus struct {
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
	Error     string `json:"error,omitempty"`
}

type stackOutput struct {
	Body struct {
		Project    string        `json:"project"`
		Categories []string      `json:"categories"`
		Global     []SettingView `json:"global"`
		Services   []ServiceView `json:"services"`
		Compose    ComposeStatus `json:"compose"`
		// The providers the VPN service connects to, for its provider setting.
		VPNProviders []catalog.VPNProvider `json:"vpnProviders"`
	}
}

type taskOutput struct {
	Body struct {
		TaskID string `json:"taskId"`
	}
}

func (s *Server) registerStack() {
	tags := []string{"stack"}

	register(s, viewer, huma.Operation{
		OperationID: "get-stack", Method: http.MethodGet, Path: "/api/stack", Tags: tags,
		Summary: "Catalog, settings and enabled services",
	}, func(ctx context.Context, _ *struct{}) (*stackOutput, error) {
		cfg, err := s.Stack.Config(ctx)
		if err != nil {
			return nil, err
		}
		cat := s.Stack.Catalog()
		out := &stackOutput{}
		out.Body.Project, out.Body.Categories, out.Body.Compose = stack.Project, catalog.Categories, s.Compose
		out.Body.Global, out.Body.VPNProviders = views(cat.Global, cfg.Global, nil), cat.VPNProviders
		for i := range cat.Services {
			m := &cat.Services[i]
			sc := cfg.Services[m.ID]
			out.Body.Services = append(out.Body.Services, ServiceView{
				ID: m.ID, Name: m.Name, Description: m.Description, Category: m.Category, Image: m.Image + ":" + stack.TagOf(m, sc, s.Stack.Paths().Arch),
				Default: m.Default, Requires: stack.RequiresOf(m, cfg), Network: stack.NetworkOf(m, cfg), VPN: m.VPN, WebPort: m.WebPort,
				Notes: m.Notes, Enabled: sc.Enabled, Settings: views(m.Settings, sc.Values, sc.Stored),
			})
		}
		return out, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "update-stack-global", Method: http.MethodPut, Path: "/api/stack/global", Tags: tags,
		Summary: "Change settings shared by all services", DefaultStatus: http.StatusNoContent, Errors: []int{422},
	}, func(ctx context.Context, in *struct {
		Body struct {
			Values map[string]string `json:"values" doc:"Setting key to value; an empty string resets to the default"`
		}
	}) (*struct{}, error) {
		return &struct{}{}, stackErr(s.Stack.UpdateGlobal(ctx, in.Body.Values))
	})

	register(s, admin, huma.Operation{
		OperationID: "update-stack-service", Method: http.MethodPut, Path: "/api/stack/services/{id}", Tags: tags,
		Summary: "Turn a service on or off and change its settings", DefaultStatus: http.StatusNoContent, Errors: []int{422},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id"`
		Body struct {
			Enabled *bool             `json:"enabled,omitempty"`
			Values  map[string]string `json:"values,omitempty" doc:"Setting key to value; an empty string resets to the default (clears a secret)"`
		}
	}) (*struct{}, error) {
		return &struct{}{}, stackErr(s.Stack.UpdateService(ctx, in.ID, in.Body.Enabled, in.Body.Values))
	})

	register(s, viewer, huma.Operation{
		OperationID: "get-stack-plan", Method: http.MethodGet, Path: "/api/stack/plan", Tags: tags,
		Summary: "What applying would change",
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body planView }, error) {
		p, err := s.Stack.Plan(ctx)
		if err != nil {
			return nil, err
		}
		out := &struct{ Body planView }{planView{Plan: p}}
		if s.Setup != nil {
			if out.Body.Unsent, err = s.Setup.Unsent(ctx); err != nil {
				return nil, err
			}
			if out.Body.Unsent {
				// A preview only: if it can't be worked out, connecting still works.
				if out.Body.Files, err = s.Setup.ConfigChanges(ctx); err != nil {
					slog.Warn("preview config changes", "err", err)
				}
			}
		}
		return out, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "connect-apps", Method: http.MethodPost, Path: "/api/stack/connect", Tags: tags,
		Summary:       "Send the current settings to the running apps, without restarting them",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, _ *struct{}) (*taskOutput, error) {
		if s.Setup == nil {
			return nil, huma.Error503ServiceUnavailable("setup isn't available")
		}
		return s.startTask("Connect apps", s.Setup.Connect), nil
	})

	register(s, admin, huma.Operation{
		OperationID: "apply-stack", Method: http.MethodPost, Path: "/api/stack/apply", Tags: tags,
		Summary:       "Apply pending changes (all, or only some services)",
		DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
	}, func(ctx context.Context, in *struct {
		Body struct {
			Services []string `json:"services,omitempty" doc:"Only these services (plus anything they need that isn't deployed yet). Empty means all."`
			DNS      bool     `json:"dns,omitempty" doc:"Then bring Cloudflare's DNS in step with the apps' names, as GET /api/setup/domain lists them"`
		}
	}) (*taskOutput, error) {
		run, err := s.Stack.PrepareApply(ctx, in.Body.Services)
		if err != nil {
			return nil, stackErr(err)
		}
		name := "Apply stack"
		if len(in.Body.Services) > 0 {
			name = "Apply " + joinNames(in.Body.Services)
		}
		return s.startTask(name, func(ctx context.Context, w io.Writer) error {
			if err := run(ctx, w); err != nil {
				return err
			}
			if s.Setup != nil && wiring.Touches(in.Body.Services) {
				if err := s.Setup.Wire(ctx, w); err != nil {
					fmt.Fprintf(w, "Applied, but some apps aren't connected yet. Fix it in Settings → Apps.\n")
				}
			}
			if s.Setup != nil && setup.TouchesQbit(in.Body.Services) {
				if err := s.Setup.SyncQbit(ctx, w); err != nil {
					fmt.Fprintf(w, "Applied, but %v\n", err)
				}
			}
			if s.Setup != nil && in.Body.DNS {
				if err := s.Setup.SyncDNS(ctx, w); err != nil {
					fmt.Fprintf(w, "Applied, but Cloudflare's DNS isn't updated: %v\n", err)
				}
			}
			return nil
		}), nil
	})
}

func (s *Server) startTask(name string, run func(context.Context, io.Writer) error) *taskOutput {
	out := &taskOutput{}
	out.Body.TaskID = s.Tasks.Start(name, run)
	return out
}

// planView is the plan, plus whether settings changed that only reach the
// apps by connecting them (Unsent), which applying doesn't show.
type planView struct {
	stack.Plan
	Unsent bool                  `json:"unsent" doc:"Settings changed since dockarr last sent them to the apps; connect the apps to send them"`
	Files  []wiring.ConfigChange `json:"files,omitempty" doc:"With unsent settings, how connecting the apps would change the config files dockarr writes for them"`
}

func views(settings []catalog.Setting, values map[string]string, stored map[string]bool) []SettingView {
	out := make([]SettingView, len(settings))
	for i, st := range settings {
		v := SettingView{Setting: st, Value: values[st.Key], IsSet: stored == nil || stored[st.Key]}
		if st.Type == catalog.TypeSecret {
			v.IsSet, v.Value = values[st.Key] != "", ""
		}
		if v.Options == nil {
			v.Options = []string{}
		}
		out[i] = v
	}
	return out
}

func joinNames(ids []string) string {
	if len(ids) > 3 {
		return ids[0] + ", " + ids[1] + " and others"
	}
	out := ids[0]
	for _, id := range ids[1:] {
		out += ", " + id
	}
	return out
}

// stackErr maps stack errors to HTTP errors.
func stackErr(err error) error {
	var ve *stack.ValidationError
	var ie *stack.IssuesError
	switch {
	case errors.As(err, &ve):
		return huma.Error422UnprocessableEntity(ve.Error(), &huma.ErrorDetail{Location: ve.Field, Message: ve.Message})
	case errors.As(err, &ie):
		details := make([]error, len(ie.Issues))
		for i, is := range ie.Issues {
			details[i] = &huma.ErrorDetail{Location: is.Service, Message: is.Message}
		}
		return huma.Error422UnprocessableEntity("fix these issues first", details...)
	case errors.Is(err, stack.ErrBusy):
		return huma.Error409Conflict(err.Error())
	}
	return err
}
