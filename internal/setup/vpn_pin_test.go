package setup

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const serversJSON = `{"protonvpn":{"version":4,"servers":[
 {"vpn":"wireguard","country":"Australia","city":"Brisbane","server_name":"AU#1","hostname":"a.protonvpn.net","port_forward":true,"ips":["10.0.0.1"]},
 {"vpn":"wireguard","country":"Australia","city":"Brisbane","server_name":"AU#2","hostname":"b.protonvpn.net","port_forward":true,"ips":["10.0.0.2"]},
 {"vpn":"wireguard","country":"Australia","city":"Sydney","server_name":"AU#3","hostname":"c.protonvpn.net","port_forward":true,"ips":["10.0.0.3"]},
 {"vpn":"wireguard","country":"Australia","city":"Brisbane","server_name":"AU#4","hostname":"d.protonvpn.net","ips":["10.0.0.4"]},
 {"vpn":"openvpn","country":"Australia","city":"Brisbane","server_name":"AU#5","hostname":"e.protonvpn.net","port_forward":true,"ips":["10.0.0.5"]},
 {"vpn":"wireguard","country":"New Zealand","city":"Auckland","server_name":"NZ#1","hostname":"n.protonvpn.net","port_forward":true,"ips":["10.0.0.9"]}
]}}`

func protonPlan(s *Service) vpnPlan {
	p, _ := s.stack.Catalog().VPNProvider("protonvpn")
	return vpnPlan{provider: p, kind: "wireguard", qbit: true}
}

// Providers that group servers by region, over OpenVPN, without port
// forwarding filters: PIA's list is read by region and connection type.
func TestServersByRegion(t *testing.T) {
	s := newService(t, &fakeDocker{})
	os.MkdirAll(filepath.Join(s.stack.Paths().AppData, gluetun), 0o755)
	os.WriteFile(filepath.Join(s.stack.Paths().AppData, gluetun, "servers.json"), []byte(`{"private internet access":{"servers":[
 {"vpn":"openvpn","region":"Netherlands","server_name":"amsterdam401","hostname":"nl.pia","port_forward":true,"ips":["10.1.0.1"]},
 {"vpn":"openvpn","region":"Netherlands","server_name":"amsterdam402","hostname":"nl2.pia","port_forward":true,"ips":["10.1.0.2"]},
 {"vpn":"openvpn","region":"US East","server_name":"ny","hostname":"us.pia","ips":["10.1.0.3"]}]}}`), 0o644)
	pia, _ := s.stack.Catalog().VPNProvider("private internet access")
	list, err := s.servers(vpnPlan{provider: pia, kind: "openvpn"})
	if err != nil || len(list) != 2 {
		t.Fatalf("servers = %d, %v (port forwarding ones only)", len(list), err)
	}
	if v, ok := pickServer(list, list[0], []string{"netherlands"}, nil); !ok || v.Hostname != "nl2.pia" {
		t.Errorf("picked %s in region Netherlands", v)
	}
	if got := list[0].String(); got != "amsterdam401 · Netherlands" {
		t.Errorf("String() = %q", got)
	}
	custom, _ := s.stack.Catalog().VPNProvider("custom")
	if _, err := s.servers(vpnPlan{provider: custom, kind: "wireguard"}); err == nil {
		t.Error("a custom server has a server list")
	}
}

func TestPickServer(t *testing.T) {
	s := newService(t, &fakeDocker{})
	os.MkdirAll(filepath.Join(s.stack.Paths().AppData, gluetun), 0o755)
	os.WriteFile(filepath.Join(s.stack.Paths().AppData, gluetun, "servers.json"), []byte(serversJSON), 0o644)
	list, err := s.servers(protonPlan(s))
	if err != nil || len(list) != 4 {
		t.Fatalf("servers = %d, %v (WireGuard with port forwarding only)", len(list), err)
	}
	a, _ := findServer(list, byHostname("a.protonvpn.net"))
	for range 20 {
		if v, _ := pickServer(list, a, nil, nil); v.Hostname != "b.protonvpn.net" {
			t.Fatalf("from AU#1 picked %s, want the other Brisbane server", v)
		}
	}
	failed := map[string]time.Time{"b.protonvpn.net": time.Now()}
	if v, _ := pickServer(list, a, nil, failed); v.Hostname != "c.protonvpn.net" {
		t.Errorf("with AU#2 failed, picked %s, want Sydney", v)
	}
	if v, _ := pickServer(list, a, []string{"new zealand"}, nil); v.Hostname != "n.protonvpn.net" {
		t.Errorf("with countries New Zealand, picked %s", v)
	}
	n, _ := findServer(list, byHostname("n.protonvpn.net"))
	if v, ok := pickServer(list, n, []string{"New Zealand"}, nil); ok {
		t.Errorf("picked %s outside the countries", v)
	}
}

// The VPN is pinned to the server it connected to, then moved when that
// server keeps failing, staying in the same city where it can.
func TestPinAndMove(t *testing.T) {
	var puts []string
	healthy := true
	d := &fakeDocker{other: func(args []string) (string, error) {
		switch args[0] {
		case "inspect":
			return "running healthy", nil
		case "logs":
			return "INFO [wireguard] Connecting to 10.0.0.1:51820\n", nil
		case "exec":
			url := args[len(args)-1]
			switch {
			case strings.HasSuffix(url, "/v1/vpn/settings") && strings.Contains(strings.Join(args, " "), "--method=PUT"):
				for _, a := range args {
					if b, ok := strings.CutPrefix(a, "--body-data="); ok {
						puts = append(puts, b)
					}
				}
				return "settings updated", nil
			case strings.HasSuffix(url, "/v1/vpn/settings"):
				return `{"provider":{"server_selection":{"hostnames":[]}}}`, nil
			case strings.HasSuffix(url, "/v1/vpn/status") && healthy:
				return `{"status":"running"}`, nil
			case strings.HasSuffix(url, "/v1/vpn/status"):
				return `{"status":"stopped"}`, nil
			}
		}
		return "", fmt.Errorf("unexpected docker call %q", args)
	}}
	s := newService(t, d)
	ipSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "ip=198.51.100.1\n") }))
	defer ipSrv.Close()
	s.TraceURL = ipSrv.URL
	os.MkdirAll(filepath.Join(s.stack.Paths().AppData, gluetun), 0o755)
	os.WriteFile(filepath.Join(s.stack.Paths().AppData, gluetun, "servers.json"), []byte(serversJSON), 0o644)
	ctx := context.Background()
	var notes []string
	note := func(app, msg string, ok bool) { notes = append(notes, msg) }
	pinned := func() string { _, p, _ := s.pinSettings(ctx); return p }

	s.healVPN(ctx, note, protonPlan(s), VPNStatus{Tunnel: "running", Port: 51820})
	if pinned() != "a.protonvpn.net" || len(puts) != 1 || !strings.Contains(puts[0], `"hostnames":["a.protonvpn.net"]`) {
		t.Fatalf("pinned %q, puts %q, notes %q", pinned(), puts, notes)
	}
	if got := s.pinnedServer(ctx); got != "AU#1 · Brisbane, Australia" {
		t.Errorf("pinnedServer = %q", got)
	}

	// Failing for a while, but not long enough: it stays.
	healthy = false
	s.healVPN(ctx, note, protonPlan(s), VPNStatus{Tunnel: "stopped"})
	if pinned() != "a.protonvpn.net" {
		t.Fatalf("moved after one bad round: %q", pinned())
	}
	s.vpnBadSince = time.Now().Add(-6 * time.Minute)
	s.healVPN(ctx, note, protonPlan(s), VPNStatus{Tunnel: "stopped"})
	if pinned() != "b.protonvpn.net" || !strings.Contains(puts[len(puts)-1], "b.protonvpn.net") {
		t.Fatalf("after 6 bad minutes pinned %q, puts %q", pinned(), puts)
	}
	if last := notes[len(notes)-1]; !strings.Contains(last, "Moved the VPN from AU#1") || !strings.Contains(last, "AU#2") {
		t.Errorf("note = %q", last)
	}

	// The countries setting changes: the pinned server no longer fits.
	healthy = true
	s.stack.UpdateService(ctx, gluetun, nil, map[string]string{"server_countries": "New Zealand"})
	s.lastMove = time.Time{}
	s.healVPN(ctx, note, protonPlan(s), VPNStatus{Tunnel: "running", Port: 51820})
	if pinned() != "n.protonvpn.net" {
		t.Errorf("after countries changed pinned %q", pinned())
	}
}

// While this machine is offline, the VPN's problem is reported with the same
// words every round, so it's sent once, and it's closed when the VPN works.
func TestVPNOffline(t *testing.T) {
	d := &fakeDocker{other: func(args []string) (string, error) {
		if args[0] == "exec" && strings.HasSuffix(args[len(args)-1], "/v1/vpn/settings") {
			return `{"provider":{"server_selection":{"hostnames":["a.protonvpn.net"]}}}`, nil
		}
		return "running healthy", nil
	}}
	s := newService(t, d)
	s.TraceURL = "http://127.0.0.1:1" // offline
	os.MkdirAll(filepath.Join(s.stack.Paths().AppData, gluetun), 0o755)
	os.WriteFile(filepath.Join(s.stack.Paths().AppData, gluetun, "servers.json"), []byte(serversJSON), 0o644)
	ctx := context.Background()
	s.pin(ctx, vpnServer{Hostname: "a.protonvpn.net"})
	var notes []string
	note := func(app, msg string, ok bool) { notes = append(notes, fmt.Sprintf("%t %s", ok, msg)) }
	s.vpnBadSince = time.Now().Add(-6 * time.Minute)
	first := s.vpnBadSince
	s.healVPN(ctx, note, protonPlan(s), VPNStatus{Tunnel: "stopped"})
	s.healVPN(ctx, note, protonPlan(s), VPNStatus{Tunnel: "stopped"})
	if len(notes) != 2 || notes[0] != notes[1] || !strings.Contains(notes[0], "since "+first.Format("15:04")+", but this machine can't reach the internet") {
		t.Fatalf("offline: %q", notes)
	}
	s.healVPN(ctx, note, protonPlan(s), VPNStatus{Tunnel: "running", Port: 51820})
	if len(notes) != 3 || notes[2] != "true Working again: the tunnel is up." {
		t.Errorf("back: %q", notes)
	}
}
