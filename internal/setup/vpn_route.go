package setup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/stack"
)

// How the VPN is set up (provider, connection type, port forwarding) and
// which apps go through it. Each routed app shares gluetun's network, so the
// kill switch covers it; the others use the stack's network as usual.

const sab = "sabnzbd"

// vpnPlan is the VPN's setup from the stack settings.
type vpnPlan struct {
	provider catalog.VPNProvider
	kind     string // wireguard or openvpn
	port     int    // the forwarded port the user reserved (manual port forwarding)
	qbit     bool   // qBittorrent goes through the VPN
}

func (s *Service) plan(e *env) vpnPlan {
	p, _ := s.stack.Catalog().VPNProvider(e.service(gluetun, catalog.VPNProviderKey))
	port := 0
	if p.PortForwarding == catalog.ForwardManual {
		port, _ = strconv.Atoi(e.service(gluetun, "forwarded_port"))
	}
	return vpnPlan{provider: p, kind: e.service(gluetun, catalog.VPNTypeKey), port: port, qbit: s.routed(e, qbit)}
}

// native reports whether gluetun gets a forwarded port from the provider.
func (p vpnPlan) native() bool { return p.provider.PortForwarding == catalog.ForwardNative }

// String is e.g. "WireGuard to ProtonVPN".
func (p vpnPlan) String() string {
	kind := map[string]string{"wireguard": "WireGuard", "openvpn": "OpenVPN"}[p.kind]
	return strings.TrimSpace(kind + " to " + p.provider.Name)
}

// healthy reports whether the tunnel works, with a forwarded port when the
// provider gives one.
func (p vpnPlan) healthy(v VPNStatus) bool {
	return v.Tunnel == "running" && (!p.native() || v.Port > 0)
}

// routed reports whether an app is set to go through the VPN.
func (s *Service) routed(e *env, id string) bool {
	mf, ok := s.stack.Catalog().Get(id)
	return ok && stack.Routed(mf, e.cfg)
}

// qbitAPI calls qBittorrent's API from inside its own container, on
// localhost, which qBittorrent trusts. That works inside the VPN or not, and
// even while it has lost gluetun's network. Its image has busybox wget.
func (s *Service) qbitAPI(ctx context.Context, path string, wgetArgs ...string) ([]byte, error) {
	args := append([]string{"wget", "-qO-", "-T", "10"}, wgetArgs...)
	out, err := host.Exec(ctx, s.docker, nil, s.stack.Container(qbit), append(args, "http://127.0.0.1:8080/api/v2/"+path)...)
	return []byte(out), err
}

// listenPort is the port qBittorrent should listen on: the VPN's forwarded
// port, or 0 for none (it keeps its own).
func (s *Service) listenPort(ctx context.Context, p vpnPlan) int {
	switch {
	case !p.qbit:
		return 0
	case p.native():
		return s.forwardedPort(ctx)
	case p.provider.PortForwarding == catalog.ForwardManual:
		return p.port
	}
	return 0
}

// qbitPeersKey is qBittorrent's port for incoming peers, published (and
// set as its listen port) while it isn't routed through the VPN.
const qbitPeersKey = "port_6881"

// vpnInterface is gluetun's tunnel interface (its VPN_INTERFACE default).
const vpnInterface = "tun0"

// syncPort does what gluetun's port forwarding up command does: binds
// qBittorrent to the tunnel's interface and listens on the forwarded port.
// Off the VPN, it lets qBittorrent use any interface again.
func (s *Service) syncPort(ctx context.Context, w io.Writer, e *env, _ Input) error {
	if e == nil {
		var err error
		if e, err = s.env(ctx); err != nil {
			return err
		}
	}
	p := s.plan(e)
	port := s.listenPort(ctx, p)
	if !p.qbit {
		port, _ = strconv.Atoi(e.service(qbit, qbitPeersKey))
	}
	if p.qbit && p.native() && port == 0 {
		return errors.New("gluetun has no forwarded port yet")
	}
	max, _ := strconv.Atoi(e.service(qbit, "max_active_downloads"))
	iface := ""
	if p.qbit {
		iface = vpnInterface
	}
	prefs := fmt.Sprintf(`{"current_network_interface":%q,"random_port":false,"upnp":false,"queueing_enabled":true,"max_active_downloads":%d`, iface, max)
	if port > 0 {
		prefs += fmt.Sprintf(`,"listen_port":%d`, port)
	}
	switch {
	case !p.qbit:
		fmt.Fprintf(w, "qBittorrent doesn't use the VPN: letting it use any interface, listening on port %d, and %d active downloads\n", port, max)
	case port > 0:
		fmt.Fprintf(w, "Setting qBittorrent's listen port to %d, on the VPN's interface %s, and %d active downloads\n", port, iface, max)
	default:
		fmt.Fprintf(w, "Binding qBittorrent to the VPN's interface %s (no forwarded port), and %d active downloads\n", iface, max)
	}
	if _, err := s.qbitAPI(ctx, "app/setPreferences", "--post-data=json="+prefs+"}"); err != nil {
		return err
	}
	s.note(ctx, w, qbitKey, qbitFingerprint(e))
	return nil
}

// TouchesQbit reports whether applying these services (none means all) can
// restart gluetun or qBittorrent, so qBittorrent must be synced afterwards.
func TouchesQbit(ids []string) bool {
	return len(ids) == 0 || slices.Contains(ids, gluetun) || slices.Contains(ids, qbit)
}

// SyncQbit points a running qBittorrent at the VPN once both are up, or off
// it when it doesn't use the VPN. gluetun does this when its port forwarding
// starts, but misses it if qBittorrent isn't answering yet; and when
// gluetun's tunnel stops (gluetun restarting or being replaced), it binds
// qBittorrent to lo with no port. So dockarr runs it after anything it does
// that restarts either.
func (s *Service) SyncQbit(ctx context.Context, w io.Writer) error {
	if st, _, err := s.containerState(ctx, qbit); err != nil || st != "running" {
		return nil
	}
	e, err := s.env(ctx)
	if err != nil {
		return err
	}
	p := s.plan(e)
	if p.qbit && p.native() {
		fmt.Fprintln(w, "Waiting for the VPN's forwarded port and qBittorrent's API")
		if !s.waitFor(ctx, 2*time.Minute, func() bool { return s.forwardedPort(ctx) > 0 && s.qbitReady(ctx) }) {
			return errors.New("the VPN's forwarded port or qBittorrent didn't come up within 2 minutes; use Sync port in Settings → qBittorrent")
		}
	} else if !s.waitFor(ctx, 2*time.Minute, func() bool { return s.qbitReady(ctx) }) {
		return errors.New("qBittorrent didn't answer within 2 minutes; use Sync port in Settings → qBittorrent")
	}
	return s.syncPort(ctx, w, e, Input{})
}

// onVPN checks that a routed app shares gluetun's network, or warns that an
// app isn't routed.
func (s *Service) onVPN(ctx context.Context, e *env, id string) Check {
	c := Check{ID: "network", Label: "All its traffic goes through the VPN", Fix: "deploy"}
	name := map[string]string{qbit: "qBittorrent", sab: "SABnzbd"}[id]
	if !s.routed(e, id) {
		c.Status, c.Fix = Warn, ""
		c.Detail = "it doesn't use the VPN, so its connections show your own IP address. Turn on Route through the VPN in " + name + "'s settings to change that."
		if id == sab {
			c.Status = OK
			c.Label, c.Detail = "Doesn't use the VPN", "it connects to your Usenet provider over SSL from your own connection. Route through the VPN in its settings sends it through Gluetun."
		}
		return c
	}
	mode, _ := s.docker.Run(ctx, nil, "inspect", "-f", "{{.HostConfig.NetworkMode}}", s.stack.Container(id))
	gid, _ := s.docker.Run(ctx, nil, "inspect", "-f", "{{.Id}}", s.stack.Container(gluetun))
	if strings.TrimSpace(mode) == "container:"+strings.TrimSpace(gid) && gid != "" {
		c.Status, c.Detail, c.Fix = OK, "shares gluetun's network, so the kill switch covers it", ""
	} else {
		c.Status, c.Detail = Fail, "not attached to gluetun's network ("+strings.TrimSpace(mode)+"). Apply gluetun and "+name+" again."
	}
	return c
}

// portCheck reports whether qBittorrent listens where the VPN setup wants.
func (s *Service) portCheck(ctx context.Context, e *env, pr qbitPrefs) Check {
	c := Check{ID: "port", Label: "Listens on the VPN's forwarded port", Fix: "syncport"}
	p := s.plan(e)
	if !p.qbit {
		c.Label = "Uses your own connection"
		want, _ := strconv.Atoi(e.service(qbit, qbitPeersKey))
		switch {
		case pr.Interface == vpnInterface:
			c.Status, c.Detail = Fail, "it's still bound to the VPN's interface ("+vpnInterface+"), which it doesn't have now. Sync port fixes it."
		case pr.ListenPort != want:
			c.Status, c.Detail = Fail, fmt.Sprintf("it listens on port %d, but the port published for incoming peers is %d. Sync port fixes it.", pr.ListenPort, want)
		default:
			c.Status, c.Fix = OK, ""
			c.Detail = fmt.Sprintf("any interface, port %d (TCP and UDP), published on this machine. Forward it on your router to %s so peers can connect in; UPnP doesn't work from inside a container.",
				want, cmp.Or(e.global("lan_ip"), "this machine"))
		}
		return c
	}
	want := s.listenPort(ctx, p)
	switch {
	case p.native() && want == 0:
		c.Status, c.Detail, c.Fix = Warn, "gluetun has no forwarded port yet", ""
	case pr.Interface != vpnInterface:
		c.Status, c.Detail = Fail, fmt.Sprintf("qBittorrent is bound to the %q interface, not the VPN's (%s), so it can't reach peers or trackers. gluetun does this while its tunnel is down.", pr.Interface, vpnInterface)
	case want == 0:
		c.Label = "Listens on the VPN"
		c.Status, c.Fix = OK, ""
		c.Detail = "on the VPN's interface. " + p.provider.Name + " forwards no port to you, so peers can't connect in; downloads still work."
		if p.provider.PortForwarding == catalog.ForwardManual {
			c.Detail = "on the VPN's interface. No forwarded port is set in Gluetun's settings, so peers can't connect in; downloads still work."
		}
	case pr.ListenPort == want && p.native():
		c.Status, c.Detail, c.Fix = OK, fmt.Sprintf("port %d; gluetun updates it whenever the port changes", want), ""
	case pr.ListenPort == want:
		c.Status, c.Detail, c.Fix = OK, fmt.Sprintf("port %d, the one you reserved with %s", want, p.provider.Name), ""
	default:
		c.Status, c.Detail = Fail, fmt.Sprintf("qBittorrent listens on %d, but the forwarded port is %d", pr.ListenPort, want)
	}
	return c
}
