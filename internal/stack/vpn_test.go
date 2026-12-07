package stack

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/catalog"
)

// realStack is a manager with the shipped catalog and the settings every
// app needs, so only what a test changes raises issues.
func realStack(t *testing.T) (*Manager, func() Rendered) {
	m, _, _ := setup(t)
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	m.cat = cat
	ctx := context.Background()
	m.UpdateService(ctx, "gluetun", nil, map[string]string{"wireguard_private_key": "wgkey="})
	m.UpdateGlobal(ctx, map[string]string{"app_password": "pw", "plex_token": "plextoken", "plex_host": "192.168.1.5"})
	return m, func() Rendered {
		cfg, err := m.Config(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return Render(cat, cfg, m.paths)
	}
}

// The default VPN renders as it did before providers and routing were
// choices, so an upgrade shows no pending change.
func TestDefaultVPNUnchanged(t *testing.T) {
	_, render := realStack(t)
	r := render()
	g := r.File.Services["gluetun"]
	if keys := slices.Sorted(maps.Keys(g.Environment)); !slices.Equal(keys, []string{"PORT_FORWARD_ONLY", "TZ",
		"VPN_PORT_FORWARDING", "VPN_PORT_FORWARDING_DOWN_COMMAND", "VPN_PORT_FORWARDING_UP_COMMAND", "VPN_SERVICE_PROVIDER", "VPN_TYPE"}) {
		t.Errorf("gluetun env = %v", keys)
	}
	if g.Environment["VPN_SERVICE_PROVIDER"] != "protonvpn" || g.Environment["VPN_TYPE"] != "wireguard" || g.Environment["VPN_PORT_FORWARDING"] != "on" {
		t.Errorf("gluetun env = %v", g.Environment)
	}
	if s := string(r.Secrets["gluetun"]); !strings.HasSuffix(s, "\nWIREGUARD_PRIVATE_KEY='wgkey='\n") || strings.Count(s, "\n") != 2 {
		t.Errorf("gluetun secrets = %q", s)
	}
	if q := r.File.Services["qbittorrent"]; q.NetworkMode != "service:gluetun" || !q.DependsOn["gluetun"].Restart || len(q.Ports) != 0 {
		t.Errorf("qbittorrent = %+v", q)
	}
	if !slices.Contains(g.Ports, "8080:8080/tcp") {
		t.Errorf("gluetun ports = %v", g.Ports)
	}
}

// Routing is per app: qBittorrent can leave the VPN, SABnzbd can join it on
// its own port, and a routed app with the VPN off is an issue, not a leak.
func TestVPNRouting(t *testing.T) {
	m, render := realStack(t)
	ctx := context.Background()
	on := true
	m.UpdateService(ctx, "sabnzbd", &on, map[string]string{"vpn": "true"})
	m.UpdateService(ctx, "qbittorrent", nil, map[string]string{"vpn": "false"})
	r := render()
	q, sab, g := r.File.Services["qbittorrent"], r.File.Services["sabnzbd"], r.File.Services["gluetun"]
	if q.NetworkMode != "" || !slices.Contains(q.Ports, "8080:8080/tcp") || q.DependsOn["gluetun"] != (Dependency{}) {
		t.Errorf("qbittorrent off the VPN = %+v", q)
	}
	if g.Environment["VPN_PORT_FORWARDING_UP_COMMAND"] != "" {
		t.Error("gluetun still pushes its port to qBittorrent")
	}
	if sab.NetworkMode != "service:gluetun" || sab.Hostname != "" || !slices.Contains(g.Ports, "8085:8085/tcp") {
		t.Errorf("sabnzbd in the VPN = %+v, gluetun ports %v", sab, g.Ports)
	}
	if p := r.INI["sabnzbd"]; p.Set["port"] != "8085" || p.Add["host_whitelist"] != "gluetun,sabnzbd" {
		t.Errorf("sabnzbd.ini patch = %+v", p)
	}
	off := false
	m.UpdateService(ctx, "gluetun", &off, nil)
	if is := render().Issues; len(is) != 1 || is[0].Service != "sabnzbd" || !strings.Contains(is[0].Message, "Gluetun") {
		t.Errorf("issues with the VPN off = %+v", is)
	}
}

// Each provider gets its own settings: OpenVPN logins go to the env file,
// ProtonVPN's gets +pmp, region providers filter by region, and an
// unsupported connection type is an issue.
func TestVPNProviders(t *testing.T) {
	m, render := realStack(t)
	ctx := context.Background()
	set := func(v map[string]string) Rendered {
		m.UpdateService(ctx, "gluetun", nil, v)
		return render()
	}
	r := set(map[string]string{"vpn_type": "openvpn", "openvpn_user": "me", "openvpn_password": "pass"})
	if s := string(r.Secrets["gluetun"]); !strings.Contains(s, "OPENVPN_USER='me+pmp'") || strings.Contains(s, "WIREGUARD") {
		t.Errorf("ProtonVPN OpenVPN secrets = %q", s)
	}
	r = set(map[string]string{"vpn_provider": "private internet access", "server_countries": "Netherlands"})
	g := r.File.Services["gluetun"]
	if g.Environment["SERVER_REGIONS"] != "Netherlands" || g.Environment["SERVER_COUNTRIES"] != "" || g.Environment["VPN_SERVICE_PROVIDER"] != "private internet access" {
		t.Errorf("PIA env = %v", g.Environment)
	}
	if s := string(r.Secrets["gluetun"]); !strings.Contains(s, "OPENVPN_USER='me'\n") {
		t.Errorf("PIA secrets = %q", s)
	}
	if is := set(map[string]string{"vpn_type": "wireguard"}).Issues; len(is) != 1 || !strings.Contains(is[0].Message, "doesn't support wireguard") {
		t.Errorf("PIA over WireGuard: issues = %+v", is)
	}
	r = set(map[string]string{"vpn_provider": "custom", "wireguard_endpoint_ip": "198.51.100.7", "wireguard_public_key": "pub=",
		"wireguard_addresses": "10.2.0.2/32", "forwarded_port": "40000"})
	g = r.File.Services["gluetun"]
	if len(r.Issues) != 0 || g.Environment["WIREGUARD_ENDPOINT_PORT"] != "51820" || g.Environment["FIREWALL_VPN_INPUT_PORTS"] != "40000" ||
		g.Environment["VPN_PORT_FORWARDING"] != "" || g.Environment["SERVER_COUNTRIES"] != "" || g.Environment["SERVER_REGIONS"] != "" {
		t.Errorf("custom: issues %+v, env %v", r.Issues, g.Environment)
	}
	if s := string(r.Secrets["gluetun"]); strings.Contains(s, "OPENVPN") {
		t.Errorf("custom WireGuard secrets = %q", s)
	}
	if is := set(map[string]string{"wireguard_endpoint_ip": ""}).Issues; len(is) != 1 || !strings.Contains(is[0].Message, "Server IP") {
		t.Errorf("custom without its IP: issues = %+v", is)
	}
}
