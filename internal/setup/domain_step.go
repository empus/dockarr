package setup

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/cloudflare"
	"github.com/empus/dockarr/internal/stack"
)

// The domain step gives every app a name on the user's domain: DNS records
// at Cloudflare pointing at this server (Traefik serves them over HTTPS on
// the LAN) and, optionally, a Cloudflare tunnel that publishes Seerr to the
// internet (domain_tunnel.go).

const managedBy = "managed by dockarr" // the comment on records dockarr creates; it changes only those

var (
	tunnelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	labelPattern  = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

func (s *Service) cloudflare(e *env) *cloudflare.Client {
	return &cloudflare.Client{HTTP: s.http, Base: s.CloudflareAPI, Token: e.global("cloudflare_api_token")}
}

func (s *Service) routes(e *env) []stack.Route {
	return stack.Routes(s.stack.Catalog(), e.cfg, s.stack.Paths())
}

// wantRecord is the DNS record a route needs.
func wantRecord(r stack.Route, lanIP string, tunnel *cloudflare.Tunnel) cloudflare.Record {
	if r.Public {
		target := ""
		if tunnel != nil {
			target = tunnel.ID + ".cfargotunnel.com"
		}
		return cloudflare.Record{Type: "CNAME", Name: r.Host, Content: target, Proxied: true, TTL: 1, Comment: managedBy}
	}
	return cloudflare.Record{Type: "A", Name: r.Host, Content: lanIP, TTL: 1, Comment: managedBy}
}

// detectLAN finds the server's address on the local network: the source
// address of its default route.
func (s *Service) detectLAN(ctx context.Context) (string, error) {
	script := `ip -4 route get 1.1.1.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p'`
	if s.mac() {
		script = `ipconfig getifaddr "$(route -n get default | awk '/interface:/{print $2}')"`
	}
	out, err := s.machine.Shell(ctx, nil, script)
	lines := strings.Fields(out)
	if err != nil || len(lines) == 0 {
		return "", fmt.Errorf("find this server's LAN address: %v", err)
	}
	ip := net.ParseIP(lines[len(lines)-1])
	if ip == nil || ip.To4() == nil {
		return "", fmt.Errorf("find this server's LAN address: got %q", out)
	}
	return ip.String(), nil
}

// split separates the names served on the LAN from those published
// through the tunnel.
func split(routes []stack.Route) (lan, public []stack.Route) {
	for _, r := range routes {
		if r.Public {
			public = append(public, r)
		} else {
			lan = append(lan, r)
		}
	}
	return lan, public
}

// checkReplace accepts only names among routes.
func checkReplace(replace []string, routes []stack.Route) error {
	for _, h := range replace {
		if !slices.ContainsFunc(routes, func(r stack.Route) bool { return r.Host == h }) {
			return &InputError{h + " isn't one of these names"}
		}
	}
	return nil
}

// zone returns the Cloudflare client and the domain's zone.
func (s *Service) zone(ctx context.Context, w io.Writer, e *env) (*cloudflare.Client, cloudflare.Zone, error) {
	domain := e.global("domain")
	if !domainPattern.MatchString(domain) {
		return nil, cloudflare.Zone{}, &InputError{"enter your domain above, e.g. example.com"}
	}
	cf := s.cloudflare(e)
	zone, err := cf.Zone(ctx, domain)
	if err != nil {
		return nil, zone, zoneError(err, domain)
	}
	if w != nil {
		fmt.Fprintf(w, "Found %s on the Cloudflare account %s\n", zone.Name, zone.Account.Name)
	}
	return cf, zone, nil
}

// setupNames fills in the LAN address, creates or updates the records of
// the names served on the LAN, starts Traefik, and connects the apps if the
// domain changed since they were. Names published through
// the tunnel are left to setupPublic. Records dockarr didn't create are
// replaced only for the names in in.Replace, and dockarr's records that no
// name uses any more are removed.
func (s *Service) setupNames(ctx context.Context, w io.Writer, e *env, in Input) error {
	lan, _ := split(s.routes(e))
	if err := checkReplace(in.Replace, lan); err != nil {
		return err
	}
	if err := s.ensureLAN(ctx, w, e); err != nil {
		return err
	}
	cf, zone, err := s.zone(ctx, w, e)
	if err != nil {
		return err
	}
	if err := s.syncRecords(ctx, w, e, cf, zone, lan, in.Replace, nil); err != nil {
		return err
	}
	if err := s.cleanUp(ctx, w, e, cf, zone); err != nil {
		return err
	}
	if err := s.deploy(ctx, w, e, "traefik"); err != nil {
		return err
	}
	s.rewire(ctx, w)
	return nil
}

// syncRecords creates or updates each route's record. Records dockarr
// didn't create are replaced only for the names in replace.
func (s *Service) syncRecords(ctx context.Context, w io.Writer, e *env, cf *cloudflare.Client, zone cloudflare.Zone, routes []stack.Route, replace []string, tunnel *cloudflare.Tunnel) error {
	for _, r := range routes {
		if !labelPattern.MatchString(strings.TrimSuffix(r.Host, "."+zone.Name)) {
			fmt.Fprintf(w, "%s: %s isn't a valid name; change its subdomain\n", r.Name, r.Host)
			continue
		}
		want := wantRecord(r, e.global("lan_ip"), tunnel)
		have, err := cf.Records(ctx, zone.ID, r.Host)
		if err != nil {
			return err
		}
		switch state, inWay := recordState(have, want); {
		case state == "missing":
			fmt.Fprintf(w, "Adding %s → %s\n", r.Host, want.Content)
			err = cf.CreateRecord(ctx, zone.ID, want)
		case state == "stale":
			fmt.Fprintf(w, "Updating %s → %s\n", r.Host, want.Content)
			err = cf.UpdateRecord(ctx, zone.ID, inWay[0].ID, want)
		case state == "taken" && slices.Contains(replace, r.Host):
			err = replaceRecord(ctx, w, cf, zone.ID, inWay, want)
		case state == "taken":
			fmt.Fprintf(w, "%s already has %s, which dockarr didn't create; left as it is\n", r.Host, describe(inWay[0]))
		}
		if err != nil {
			return fmt.Errorf("%s: %w", r.Host, err)
		}
	}
	return nil
}

func (s *Service) checkDomain(ctx context.Context, _ io.Writer, e *env) []Check {
	domain := e.global("domain")
	c := Check{ID: "domain", Label: "Domain", Status: OK, Detail: domain}
	if !domainPattern.MatchString(domain) {
		c.Status, c.Detail = Fail, "enter your domain above, e.g. example.com"
		return []Check{c}
	}
	out := []Check{c}
	if e.global("cloudflare_api_token") == "" {
		return append(out, Check{ID: "cloudflare", Label: "Cloudflare", Status: Fail, Detail: "create a Cloudflare API token and paste it above"})
	}
	cf, zone, err := s.zone(ctx, nil, e)
	if err != nil {
		return append(out, Check{ID: "cloudflare", Label: "Cloudflare", Status: Fail, Detail: err.Error()})
	}
	out = append(out, Check{ID: "cloudflare", Label: "Cloudflare", Status: OK, Detail: "the token manages " + zone.Name})

	lan, public := split(s.routes(e))
	lanIP := e.global("lan_ip")
	if lanIP == "" {
		out = append(out, Check{ID: "dns", Label: "DNS records", Status: Fail, Detail: "Set up names finds this server's LAN address and creates them", Fix: "connect"})
	} else {
		dns, ok := s.checkRecords(ctx, cf, zone, lan, lanIP, nil, Check{ID: "dns", Label: "DNS records", Fix: "connect"})
		out = append(out, dns)
		if e.on("traefik") {
			out = append(out, s.checkHTTPS(ctx, lan, lanIP, ok)...)
		}
	}
	out = append(out, s.unusedCheck(ctx, e, cf, zone)...)
	switch {
	case e.on(stack.TunnelService):
		out = append(out, s.checkPublic(ctx, e, cf, zone, public)...)
	case s.stillPublished(ctx):
		out = append(out, Check{ID: "tunnel", Label: "Cloudflare tunnel", Status: Fail, Fix: "tunnel",
			Detail: "public access is off, but cloudflared still publishes Seerr. Stop public access stops it."})
	}
	return out
}

// checkHTTPS asks Traefik on this server for an app's certificate, then
// checks that this machine resolves the apps' names to this server. It
// tests a name whose record is right (ok), so a record that's still in the
// way isn't taken for a resolver problem.
func (s *Service) checkHTTPS(ctx context.Context, routes []stack.Route, lanIP string, ok map[string]bool) []Check {
	i := slices.IndexFunc(routes, func(r stack.Route) bool { return !r.Public && ok[r.Host] })
	if i < 0 {
		i = slices.IndexFunc(routes, func(r stack.Route) bool { return !r.Public })
	}
	if i < 0 {
		return nil
	}
	host := routes[i].Host
	c := Check{ID: "https", Label: "HTTPS", Status: OK}
	d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{ServerName: host}}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(lanIP, "443"))
	switch {
	case err != nil && strings.Contains(err.Error(), "expired"):
		c.Status, c.Fix, c.Detail = Fail, "connect", fmt.Sprintf("The certificate for %s has expired: Traefik couldn't renew it, usually because the Cloudflare token stopped working. Traefik's log on the Apps page says why; Set up names applies the token again.", host)
	case err != nil && strings.Contains(err.Error(), "certificate"):
		c.Status, c.Detail = Warn, "Traefik is still getting the certificate from Let's Encrypt; this can take a few minutes. Its log shows any problem."
	case err != nil:
		c.Status, c.Fix, c.Detail = Fail, "connect", fmt.Sprintf("Traefik doesn't answer at %s:443 (%v). Set up names starts it.", lanIP, err)
	default:
		cert := conn.(*tls.Conn).ConnectionState().PeerCertificates[0]
		conn.Close()
		c.Detail = fmt.Sprintf("https://%s has a valid certificate (%s, until %s)", host, cert.Issuer.Organization, cert.NotAfter.Format("2 Jan 2006"))
		if left := time.Until(cert.NotAfter); left < certRenewBy {
			c.Status, c.Fix = Fail, "connect"
			c.Detail = fmt.Sprintf("The certificate for %s expires on %s and hasn't been renewed (Traefik renews it a month ahead), usually because the Cloudflare token stopped working. Traefik's log on the Apps page says why; Set up names applies the token again.", host, cert.NotAfter.Format("2 Jan 2006"))
		}
	}
	if !ok[host] {
		return []Check{c} // no name points here yet
	}
	r := Check{ID: "resolve", Label: "Names on your network", Status: OK, Detail: host + " resolves to " + lanIP}
	addrs, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil || !slices.Contains(addrs, lanIP) {
		r.Status = Warn
		r.Detail = fmt.Sprintf("%s doesn't resolve to %s here (%v). DNS records can take a few minutes to appear. "+
			"If it stays this way, your router may block public names that point to private addresses (DNS rebinding protection): "+
			"allow your domain in its DNS settings (e.g. rebind-domain-ok=/%s/ in dnsmasq or OpenWrt, or a private-domain in pfSense).",
			host, lanIP, cmpErr(err, addrs), strings.SplitN(host, ".", 2)[1])
	}
	return []Check{c, r}
}

// certRenewBy is how long before it expires a certificate should have been
// renewed: Traefik renews Let's Encrypt's 30 days ahead.
const certRenewBy = 14 * 24 * time.Hour

// cmpStatus returns the worse of two statuses.
func cmpStatus(a, b string) string {
	order := []string{Skip, OK, Warn, Fail}
	if slices.Index(order, b) > slices.Index(order, a) {
		return b
	}
	return a
}

func cmpErr(err error, addrs []string) string {
	if err != nil {
		return err.Error()
	}
	return "got " + strings.Join(addrs, ", ")
}
