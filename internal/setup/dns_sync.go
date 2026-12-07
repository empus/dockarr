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

// Keeping Cloudflare in step with the apps' names from anywhere: after an
// apply, and from the Stack page and the apps' pages (the domain step's sync
// action). Like the domain step's other actions, it changes only records
// dockarr created, plus the names the user asks to replace.

// dnsReady reports whether the domain and token are in, so Cloudflare can
// be read.
func dnsReady(e *env) bool {
	return domainPattern.MatchString(e.global("domain")) && e.global("cloudflare_api_token") != ""
}

// unused returns dockarr's records that no app's name uses any more and
// that still point at this server or its tunnel. Records pointing anywhere
// else are left alone, even with dockarr's comment.
func unused(ctx context.Context, cf *cloudflare.Client, zone cloudflare.Zone, routes []stack.Route, lanIP string, tunnel *cloudflare.Tunnel) ([]cloudflare.Record, error) {
	mine, err := cf.Commented(ctx, zone.ID, managedBy)
	if err != nil {
		return nil, fmt.Errorf("read dockarr's records: %w", err)
	}
	var out []cloudflare.Record
	for _, r := range mine {
		used := slices.ContainsFunc(routes, func(rt stack.Route) bool { return strings.EqualFold(rt.Host, r.Name) })
		here := (r.Type == "A" && lanIP != "" && r.Content == lanIP) ||
			(r.Type == "CNAME" && tunnel != nil && r.Content == tunnel.ID+".cfargotunnel.com")
		if !used && here {
			out = append(out, r)
		}
	}
	return out, nil
}

// cleanUp removes dockarr's records that no app's name uses any more.
func (s *Service) cleanUp(ctx context.Context, w io.Writer, e *env, cf *cloudflare.Client, zone cloudflare.Zone) error {
	tunnel, _ := s.findTunnel(ctx, e, cf, zone) // without it, only the LAN records are checked
	old, err := unused(ctx, cf, zone, s.routes(e), e.global("lan_ip"), tunnel)
	if err != nil {
		return err
	}
	for _, r := range old {
		fmt.Fprintf(w, "Removing %s: %s (no app uses this name now)\n", r.Name, describe(r))
		if err := cf.DeleteRecord(ctx, zone.ID, r.ID); err != nil {
			return fmt.Errorf("%s: %w", r.Name, err)
		}
	}
	return nil
}

// tunnelRules is the tunnel's routing for the public names, ending with
// the catch-all Cloudflare requires.
func tunnelRules(public []stack.Route) []cloudflare.Ingress {
	rules := make([]cloudflare.Ingress, 0, len(public)+1)
	for _, r := range public {
		rules = append(rules, cloudflare.Ingress{Hostname: r.Host, Service: r.URL})
	}
	return append(rules, cloudflare.Ingress{Service: "http_status:404"})
}

// routeTunnel points the tunnel at the public apps, when it doesn't already.
func routeTunnel(ctx context.Context, w io.Writer, cf *cloudflare.Client, zone cloudflare.Zone, t *cloudflare.Tunnel, public []stack.Route) error {
	want := tunnelRules(public)
	if have, err := cf.Ingress(ctx, zone.Account.ID, t.ID); err == nil && slices.Equal(have, want) {
		return nil
	}
	for _, r := range public {
		fmt.Fprintf(w, "The tunnel publishes %s at https://%s\n", r.Name, r.Host)
	}
	if err := cf.SetIngress(ctx, zone.Account.ID, t.ID, want); err != nil {
		return fmt.Errorf("configure the tunnel: %w", err)
	}
	return nil
}

// ensureLAN fills in this server's LAN address when it isn't set yet.
func (s *Service) ensureLAN(ctx context.Context, w io.Writer, e *env) error {
	if e.global("lan_ip") != "" {
		return nil
	}
	ip, err := s.detectLAN(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "This server's LAN address is %s\n", ip)
	if err := s.stack.UpdateGlobal(ctx, map[string]string{"lan_ip": ip}); err != nil {
		return err
	}
	e.cfg.Global["lan_ip"] = ip
	return nil
}

// syncDNS brings Cloudflare in step with the apps' names: it adds and
// updates the records, points the tunnel at the public apps (once public
// access is set up), and removes dockarr's records that no name uses. It
// restarts nothing. Records dockarr didn't create are replaced only for the
// names in in.Replace.
func (s *Service) syncDNS(ctx context.Context, w io.Writer, e *env, in Input) error {
	if !dnsReady(e) {
		return &InputError{"enter your domain and Cloudflare token first (Settings → Domain)"}
	}
	lan, public := split(s.routes(e))
	if err := checkReplace(in.Replace, append(lan, public...)); err != nil {
		return err
	}
	if len(lan) > 0 {
		if err := s.ensureLAN(ctx, w, e); err != nil {
			return err
		}
	}
	cf, zone, err := s.zone(ctx, w, e)
	if err != nil {
		return err
	}
	if err := s.syncRecords(ctx, w, e, cf, zone, lan, in.Replace, nil); err != nil {
		return err
	}
	tunnel, err := s.findTunnel(ctx, e, cf, zone)
	switch {
	case err != nil:
		return err
	case tunnel == nil && len(public) > 0:
		fmt.Fprintln(w, "Public access isn't set up yet, so the public names are left as they are. Settings → Domain → Set up public access sets it up.")
	case tunnel != nil:
		if err := routeTunnel(ctx, w, cf, zone, tunnel, public); err != nil {
			return err
		}
		if err := s.syncRecords(ctx, w, e, cf, zone, public, in.Replace, tunnel); err != nil {
			return err
		}
	}
	if err := s.cleanUp(ctx, w, e, cf, zone); err != nil {
		return err
	}
	fmt.Fprintln(w, "Cloudflare's DNS matches the apps' names")
	return nil
}

// SyncDNS brings Cloudflare in step with the apps' names, as the domain
// step's sync action does, after an apply. With no domain set up, it does
// nothing.
func (s *Service) SyncDNS(ctx context.Context, w io.Writer) error {
	e, err := s.env(ctx)
	if err != nil || !dnsReady(e) {
		return err
	}
	return s.syncDNS(ctx, w, e, Input{})
}

// syncNewNames adds the names of apps a setup step just deployed to
// Cloudflare, as an apply from the Stack page does, when a domain is set up
// and one of them has a name. A failure is reported, not returned: the apps
// are deployed, and Settings → Domain syncs DNS again.
func (s *Service) syncNewNames(ctx context.Context, w io.Writer, e *env, applied []string) {
	if !dnsReady(e) || !slices.ContainsFunc(s.routes(e), func(r stack.Route) bool { return slices.Contains(applied, r.ID) }) {
		return
	}
	fmt.Fprintln(w, "Adding their names to Cloudflare's DNS")
	if err := s.syncDNS(ctx, w, e, Input{}); err != nil {
		fmt.Fprintf(w, "Deployed, but Cloudflare's DNS isn't updated: %v. Sync DNS in Settings → Domain updates it.\n", err)
	}
}

// unusedCheck reports dockarr's records that no app's name uses any more.
func (s *Service) unusedCheck(ctx context.Context, e *env, cf *cloudflare.Client, zone cloudflare.Zone) []Check {
	tunnel, _ := s.findTunnel(ctx, e, cf, zone)
	old, err := unused(ctx, cf, zone, s.routes(e), e.global("lan_ip"), tunnel)
	if err != nil || len(old) == 0 {
		return nil
	}
	names := make([]string, len(old))
	for i, r := range old {
		names[i] = r.Name
	}
	return []Check{{ID: "unused", Label: "Old names", Status: Warn, Fix: "connect",
		Detail: "still point here, but no app uses them now: " + strings.Join(names, ", ") + ". Set up names removes them."}}
}
