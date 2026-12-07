package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/cloudflare"
	"github.com/empus/dockarr/internal/stack"
)

// DNSRecord is one app's name on the domain: the record it needs and the
// records in its way.
type DNSRecord struct {
	Host   string   `json:"host"`
	ID     string   `json:"id" doc:"The app's service ID (or dockarr, plex); empty for a name no app uses"`
	App    string   `json:"app"`
	Public bool     `json:"public" doc:"Published through the tunnel (set up by the tunnel action) rather than served on the LAN (the connect action)"`
	State  string   `json:"state" enum:"ok,missing,stale,taken,waiting,unused" doc:"ok; missing or stale (syncing fixes it); taken (records dockarr didn't create, replaced only when asked); waiting (for the tunnel); unused (dockarr's record of a name no app uses now, which syncing removes)"`
	Want   string   `json:"want" doc:"The record dockarr sets, e.g. \"A 192.168.1.5\""`
	Have   []string `json:"have" doc:"The records in the way, e.g. \"A 192.168.1.9\"; replacing changes the first and deletes the rest"`
}

// DomainState is the apps' DNS records, and whether the tunnel's routing
// is out of date.
type DomainState struct {
	Records        []DNSRecord `json:"records"`
	TunnelOutdated bool        `json:"tunnelOutdated" doc:"The tunnel doesn't route the public names as they are now; syncing updates it"`
	Error          string      `json:"error,omitempty" doc:"Why the records can't be read"`
}

// conflicts reports whether a record of type have stands in the way of one
// of type want: a CNAME can't share its name, and an A name's other
// addresses would send some clients elsewhere. Other types (TXT, MX…) can
// stay.
func conflicts(want, have string) bool {
	return want == "CNAME" || have == "A" || have == "AAAA" || have == "CNAME"
}

// recordState compares a name's records with the one it needs: "ok",
// "missing", "stale" (dockarr's own record, out of date) or "taken" (a record
// dockarr didn't create, which it replaces only when asked). It also returns
// the records in the way.
func recordState(have []cloudflare.Record, want cloudflare.Record) (string, []cloudflare.Record) {
	var inWay []cloudflare.Record
	for _, h := range have {
		if conflicts(want.Type, h.Type) {
			inWay = append(inWay, h)
		}
	}
	for _, h := range inWay {
		if h.Type == want.Type && h.Content == want.Content && h.Proxied == want.Proxied {
			return "ok", nil
		}
	}
	switch {
	case len(inWay) == 0:
		return "missing", nil
	case slices.ContainsFunc(inWay, func(h cloudflare.Record) bool { return h.Comment != managedBy }):
		return "taken", inWay
	}
	return "stale", inWay
}

func describe(r cloudflare.Record) string {
	s := r.Type + " " + r.Content
	if r.Proxied {
		s += " (proxied)"
	}
	return s
}

// records reads each route's records and compares them with the one it
// needs. Public routes wait for the tunnel when it's on but not there.
func (s *Service) records(ctx context.Context, cf *cloudflare.Client, zone cloudflare.Zone, routes []stack.Route, lanIP string, tunnel *cloudflare.Tunnel) ([]DNSRecord, error) {
	out := []DNSRecord{}
	for _, r := range routes {
		want := wantRecord(r, lanIP, tunnel)
		rec := DNSRecord{Host: r.Host, ID: r.ID, App: r.Name, Public: r.Public, Want: describe(want), Have: []string{}}
		if lanIP == "" && !r.Public {
			rec.Want = "A (this server's LAN address)"
		}
		have, err := cf.Records(ctx, zone.ID, r.Host)
		if err != nil {
			return nil, err
		}
		var inWay []cloudflare.Record
		rec.State, inWay = recordState(have, want)
		for _, h := range inWay {
			rec.Have = append(rec.Have, describe(h))
		}
		if r.Public && tunnel == nil {
			rec.State, rec.Want = "waiting", "CNAME to the tunnel (proxied)"
		}
		out = append(out, rec)
	}
	return out, nil
}

// DomainRecords lists the records of every app's name, and dockarr's
// records that no name uses any more.
func (s *Service) DomainRecords(ctx context.Context) (DomainState, error) {
	st := DomainState{Records: []DNSRecord{}}
	e, err := s.env(ctx)
	if err != nil {
		return st, err
	}
	domain := e.global("domain")
	if !domainPattern.MatchString(domain) || e.global("cloudflare_api_token") == "" {
		return st, nil
	}
	cf := s.cloudflare(e)
	zone, err := cf.Zone(ctx, domain)
	if err != nil {
		st.Error = zoneError(err, domain).Error()
		return st, nil
	}
	tunnel, _ := s.findTunnel(ctx, e, cf, zone)
	routes := s.routes(e)
	if st.Records, err = s.records(ctx, cf, zone, routes, e.global("lan_ip"), tunnel); err != nil {
		st.Error = err.Error()
		return st, nil
	}
	old, err := unused(ctx, cf, zone, routes, e.global("lan_ip"), tunnel)
	if err != nil {
		st.Error = err.Error()
	}
	for _, r := range old {
		st.Records = append(st.Records, DNSRecord{Host: r.Name, App: "no app uses it", Public: r.Type == "CNAME",
			State: "unused", Want: "removed", Have: []string{describe(r)}})
	}
	if tunnel != nil {
		_, public := split(routes)
		have, err := cf.Ingress(ctx, zone.Account.ID, tunnel.ID)
		st.TunnelOutdated = err == nil && !slices.Equal(have, tunnelRules(public))
	}
	return st, nil
}

// replaceRecord points a name at what dockarr needs, when the user asked
// to replace records dockarr didn't create: the first record in the way is
// changed, any others in the way are deleted. Each change is printed with
// the old value, so it can be put back by hand.
func replaceRecord(ctx context.Context, w io.Writer, cf *cloudflare.Client, zone string, inWay []cloudflare.Record, want cloudflare.Record) error {
	for i, h := range inWay {
		if i == 0 {
			fmt.Fprintf(w, "Replacing %s: %s → %s\n", want.Name, describe(h), describe(want))
			if err := cf.UpdateRecord(ctx, zone, h.ID, want); err != nil {
				return err
			}
			continue
		}
		fmt.Fprintf(w, "Deleting %s: %s (it would send some clients elsewhere)\n", want.Name, describe(h))
		if err := cf.DeleteRecord(ctx, zone, h.ID); err != nil {
			return err
		}
	}
	return nil
}

// zoneError explains why the domain's zone can't be read.
func zoneError(err error, domain string) error {
	if cloudflare.Denied(err) {
		return fmt.Errorf("Cloudflare refused the token (%v). Check it's pasted correctly and has Zone → Zone → Read and Zone → DNS → Edit, with %s under Zone Resources", err, domain)
	}
	return err
}

// errTunnelDenied is a token without the tunnel permission.
var errTunnelDenied = errors.New("the token can't manage Cloudflare tunnels. In Cloudflare, edit the token (My Profile → API Tokens → Edit) and tick Argo Tunnel (Legacy) → Edit (under Cloudflare One / Zero Trust; search the permissions for Tunnel)")

// findTunnel returns dockarr's tunnel, or nil when the tunnel is off or not
// created yet.
func (s *Service) findTunnel(ctx context.Context, e *env, cf *cloudflare.Client, zone cloudflare.Zone) (*cloudflare.Tunnel, error) {
	if sc := e.cfg.Services[stack.TunnelService]; sc == nil || !sc.Enabled {
		return nil, nil
	}
	name, err := tunnelName(e)
	if err != nil {
		return nil, err
	}
	t, err := cf.FindTunnel(ctx, zone.Account.ID, name)
	switch {
	case cloudflare.Denied(err):
		return nil, errTunnelDenied
	case err != nil:
		return nil, fmt.Errorf("find the tunnel: %w", err)
	}
	return t, nil
}

// tunnelName is this installation's Cloudflare tunnel (cloudflared's
// tunnel_name setting). Each installation needs its own: a tunnel has one
// set of routes, and Cloudflare spreads visitors over every connector.
func tunnelName(e *env) (string, error) {
	n := e.service(stack.TunnelService, "tunnel_name")
	if !tunnelPattern.MatchString(n) {
		return "", &InputError{"the tunnel name must be letters, digits, dots, dashes or underscores, like dockarr-2"}
	}
	return n, nil
}

// fixLabels names the buttons of the domain step's actions.
var fixLabels = map[string]string{"connect": "Set up names", "tunnel": "Set up public access"}

// checkRecords reports the records as c (whose Fix is the action that sets
// them up), and the names that are already right.
func (s *Service) checkRecords(ctx context.Context, cf *cloudflare.Client, zone cloudflare.Zone, routes []stack.Route, lanIP string, tunnel *cloudflare.Tunnel, c Check) (Check, map[string]bool) {
	fix := c.Fix
	c.Status, c.Fix = OK, ""
	recs, err := s.records(ctx, cf, zone, routes, lanIP, tunnel)
	if err != nil {
		c.Status, c.Detail = Fail, err.Error()
		return c, nil
	}
	ok := map[string]bool{}
	var missing, taken []string
	for _, r := range recs {
		switch r.State {
		case "ok":
			ok[r.Host] = true
		case "taken":
			taken = append(taken, fmt.Sprintf("%s has %s, which dockarr didn't create", r.Host, strings.Join(r.Have, ", ")))
		case "waiting":
		default:
			missing = append(missing, r.Host)
		}
	}
	c.Detail = fmt.Sprintf("%d of %d names point to this server (%s)", len(ok), len(recs), lanIP)
	if tunnel != nil {
		c.Detail = fmt.Sprintf("%d of %d names point to the tunnel", len(ok), len(recs))
	}
	if len(missing) > 0 {
		c.Status, c.Fix = Fail, fix
		c.Detail += fmt.Sprintf("\nMissing or out of date (%s fixes these): %s", fixLabels[fix], strings.Join(missing, ", "))
	}
	if len(taken) > 0 {
		c.Status = cmpStatus(c.Status, Warn)
		c.Detail += "\n" + strings.Join(taken, "\n") +
			"\ndockarr leaves these as they are. To use the names for dockarr, select them in the records list and replace them."
	}
	return c, ok
}
