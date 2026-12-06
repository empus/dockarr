package setup

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/cloudflare"
	"github.com/empus/dockarr/internal/stack"
)

// Public access: a Cloudflare tunnel publishes the Public apps (Seerr) to
// the internet, so no ports are opened on the router. It's optional and set
// up on its own, after the names on the LAN.

// setupPublic creates the tunnel (once), points it at the public apps,
// gives cloudflared its token, points the public names at the tunnel, starts
// cloudflared and waits a little for it to connect. With public access
// turned off, it stops publishing instead.
func (s *Service) setupPublic(ctx context.Context, w io.Writer, e *env, in Input) error {
	if !e.on(stack.TunnelService) {
		return s.stopPublic(ctx, w, e)
	}
	_, public := split(s.routes(e))
	if err := checkReplace(in.Replace, public); err != nil {
		return err
	}
	cf, zone, err := s.zone(ctx, w, e)
	if err != nil {
		return err
	}
	tunnel, err := s.setupTunnel(ctx, w, e, cf, zone, public)
	if err != nil {
		return err
	}
	if err := s.syncRecords(ctx, w, e, cf, zone, public, in.Replace, tunnel); err != nil {
		return err
	}
	if err := s.deploy(ctx, w, e, stack.TunnelService); err != nil {
		return err
	}
	fmt.Fprintln(w, "Waiting for cloudflared to connect to Cloudflare…")
	connected := s.waitFor(ctx, 15*s.Wait, func() bool {
		t, err := cf.FindTunnel(ctx, zone.Account.ID, tunnelName)
		return err == nil && t != nil && t.Status == "healthy"
	})
	if connected {
		fmt.Fprintln(w, "The tunnel is connected")
	} else {
		fmt.Fprintln(w, "cloudflared hasn't connected yet; the status updates when it does. Its log shows any problem.")
	}
	return nil
}

// stillPublished reports whether cloudflared is deployed although public
// access is off: it keeps publishing until it's removed.
func (s *Service) stillPublished(ctx context.Context) bool {
	plan, err := s.stack.Plan(ctx)
	return err == nil && slices.ContainsFunc(plan.Changes, func(c stack.Change) bool { return c.Service == stack.TunnelService && c.Action == "remove" })
}

// stopPublic removes cloudflared, then points the names it published back
// at this server, like the other apps'.
func (s *Service) stopPublic(ctx context.Context, w io.Writer, e *env) error {
	if !s.stillPublished(ctx) {
		return &InputError{"public access is off, and nothing is published"}
	}
	fmt.Fprintln(w, "Stopping cloudflared")
	run, err := s.stack.PrepareApply(ctx, []string{stack.TunnelService})
	if err != nil {
		return err
	}
	if err := run(ctx, w); err != nil {
		return err
	}
	fmt.Fprintln(w, "Seerr isn't published on the internet anymore. Its names now point to this server.")
	return s.setupNames(ctx, w, e, Input{})
}

// setupTunnel creates the tunnel (once), points it at the public apps, and
// gives cloudflared its token.
func (s *Service) setupTunnel(ctx context.Context, w io.Writer, e *env, cf *cloudflare.Client, zone cloudflare.Zone, public []stack.Route) (*cloudflare.Tunnel, error) {
	t, err := s.findTunnel(ctx, e, cf, zone)
	if err != nil {
		return nil, err
	}
	if t == nil {
		fmt.Fprintf(w, "Creating the Cloudflare tunnel %q\n", tunnelName)
		created, err := cf.CreateTunnel(ctx, zone.Account.ID, tunnelName)
		if err != nil {
			return nil, fmt.Errorf("create the tunnel: %w", err)
		}
		t = &created
	}
	var rules []cloudflare.Ingress
	for _, r := range public {
		fmt.Fprintf(w, "The tunnel publishes %s at https://%s\n", r.Name, r.Host)
		rules = append(rules, cloudflare.Ingress{Hostname: r.Host, Service: r.URL})
	}
	rules = append(rules, cloudflare.Ingress{Service: "http_status:404"})
	if err := cf.SetIngress(ctx, zone.Account.ID, t.ID, rules); err != nil {
		return nil, fmt.Errorf("configure the tunnel: %w", err)
	}
	tok, err := cf.TunnelToken(ctx, zone.Account.ID, t.ID)
	if err != nil {
		return nil, fmt.Errorf("get the tunnel's token: %w", err)
	}
	if e.service(stack.TunnelService, "tunnel_token") != tok {
		if err := s.stack.UpdateService(ctx, stack.TunnelService, nil, map[string]string{"tunnel_token": tok}); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// checkPublic reports the tunnel's connection and the public names'
// records.
func (s *Service) checkPublic(ctx context.Context, e *env, cf *cloudflare.Client, zone cloudflare.Zone, public []stack.Route) []Check {
	tunnel, err := s.findTunnel(ctx, e, cf, zone)
	if err != nil {
		return []Check{{ID: "tunnel", Label: "Cloudflare tunnel", Status: Fail, Detail: err.Error()}}
	}
	out := []Check{tunnelCheck(tunnel, public)}
	if tunnel != nil {
		c, _ := s.checkRecords(ctx, cf, zone, public, "", tunnel, Check{ID: "public", Label: "Public names", Fix: "tunnel"})
		out = append(out, c)
	}
	return out
}

func tunnelCheck(t *cloudflare.Tunnel, public []stack.Route) Check {
	c := Check{ID: "tunnel", Label: "Cloudflare tunnel", Status: Fail, Fix: "tunnel"}
	switch {
	case t == nil:
		c.Detail = "not created yet. Set up public access creates it."
	case t.Status == "healthy":
		c.Status, c.Fix = OK, ""
		c.Detail = "connected; publishes " + strings.Join(publicURLs(public), ", ")
	case t.Status == "degraded":
		c.Status, c.Detail = Warn, "connected, but some of its connections are down"
	default:
		c.Detail = "cloudflared isn't connected (" + t.Status + "). Set up public access starts it."
	}
	return c
}

func publicURLs(public []stack.Route) []string {
	out := []string{}
	for _, r := range public {
		out = append(out, "https://"+r.Host)
	}
	return out
}

// TunnelState is the tunnel's live status, cheap enough to poll.
type TunnelState struct {
	Enabled bool     `json:"enabled" doc:"Public access (cloudflared) is turned on"`
	Status  string   `json:"status" enum:"off,unset,missing,inactive,degraded,healthy,down,error" doc:"off; unset (no domain or token yet); missing (not created yet); Cloudflare's status of the tunnel; or error"`
	Detail  string   `json:"detail,omitempty"`
	URLs    []string `json:"urls" doc:"The public apps' addresses"`
}

// TunnelStatus reads the tunnel's status from Cloudflare.
func (s *Service) TunnelStatus(ctx context.Context) (TunnelState, error) {
	st := TunnelState{Status: "off", URLs: []string{}}
	e, err := s.env(ctx)
	if err != nil {
		return st, err
	}
	if st.Enabled = e.on(stack.TunnelService); !st.Enabled {
		return st, nil
	}
	_, public := split(s.routes(e))
	st.URLs = publicURLs(public)
	if !domainPattern.MatchString(e.global("domain")) || e.global("cloudflare_api_token") == "" {
		st.Status = "unset"
		return st, nil
	}
	cf, zone, err := s.zone(ctx, nil, e)
	var t *cloudflare.Tunnel
	if err == nil {
		t, err = s.findTunnel(ctx, e, cf, zone)
	}
	switch {
	case err != nil:
		st.Status, st.Detail = "error", err.Error()
	case t == nil:
		st.Status = "missing"
	default:
		st.Status = t.Status
		if c := tunnelCheck(t, public); c.Status != OK {
			st.Detail = c.Detail
		}
	}
	return st, nil
}
