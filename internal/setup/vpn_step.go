package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/stack"
)

const (
	gluetun = "gluetun"
	qbit    = "qbittorrent"
)

// inGluetun runs wget inside gluetun's network namespace, where gluetun's
// control server (:8000) listens on localhost. It isn't published.
func (s *Service) inGluetun(ctx context.Context, url string, wgetArgs ...string) ([]byte, error) {
	// One try: gluetun's GNU wget otherwise retries up to 20 times.
	args := append([]string{"wget", "-qO-", "-T", "10", "-t", "1"}, wgetArgs...)
	out, err := host.Exec(ctx, s.docker, nil, s.stack.Container(gluetun), append(args, url)...)
	return []byte(out), err
}

func (s *Service) control(ctx context.Context, path string, v any) error {
	out, err := s.inGluetun(ctx, "http://127.0.0.1:8000"+path)
	if err != nil {
		return fmt.Errorf("gluetun control server %s: %w", path, err)
	}
	return json.Unmarshal(out, v)
}

func (s *Service) setVPN(ctx context.Context, status string) error {
	// gluetun answers once its port forwarding commands finish, which it
	// allows up to 60 seconds.
	_, err := s.inGluetun(ctx, "http://127.0.0.1:8000/v1/vpn/status", "-T", "90",
		"--method=PUT", "--header=Content-Type: application/json", `--body-data={"status":"`+status+`"}`)
	return err
}

type exitIP struct {
	IP      string `json:"public_ip"`
	Country string `json:"country"`
	City    string `json:"city"`
}

// containerState returns "<status> <health>" for a container, or an error if
// it doesn't exist.
func (s *Service) containerState(ctx context.Context, name string) (status, health string, err error) {
	out, err := s.docker.Run(ctx, nil, "inspect", "-f", "{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}", s.stack.Container(name))
	if err != nil {
		return "", "", fmt.Errorf("%s is not deployed", name)
	}
	f := strings.Fields(out)
	if len(f) == 0 {
		return "", "", fmt.Errorf("%s has no state", name)
	}
	if len(f) == 1 {
		return f[0], "", nil
	}
	return f[0], f[1], nil
}

func (s *Service) vpnUp(ctx context.Context) bool {
	var st struct{ Status string }
	var ip exitIP
	return s.control(ctx, "/v1/vpn/status", &st) == nil && st.Status == "running" &&
		s.control(ctx, "/v1/publicip/ip", &ip) == nil && ip.IP != ""
}

func (s *Service) forwardedPort(ctx context.Context) int {
	var pf struct{ Port int }
	s.control(ctx, "/v1/portforward", &pf)
	return pf.Port
}

// deployVPN applies gluetun (or starts it) and waits for the tunnel and,
// when the provider gives one, a forwarded port.
func (s *Service) deployVPN(ctx context.Context, w io.Writer, e *env, _ Input) error {
	p := s.plan(e)
	if p.provider.ID == "" {
		return &InputError{"choose your VPN provider above"}
	}
	if !p.provider.HasType(p.kind) {
		return &InputError{fmt.Sprintf("%s doesn't support %s here; choose %s", p.provider.Name, p.kind, strings.Join(p.provider.Types, " or "))}
	}
	if err := s.applyOrStart(ctx, w, gluetun); err != nil {
		return err
	}
	fmt.Fprintf(w, "› Waiting for the VPN to connect: %s (gluetun's log follows)\n", p)
	if !s.waitVPN(ctx, w, "the VPN to connect", 120*time.Second, func() bool { return s.vpnUp(ctx) }) {
		return errors.New("the VPN didn't connect within 2 minutes; check the gluetun logs above or in Apps → gluetun")
	}
	if p.native() {
		fmt.Fprintln(w, "› Connected. Waiting for a forwarded port")
		if !s.waitVPN(ctx, w, "a forwarded port", 60*time.Second, func() bool { return s.forwardedPort(ctx) > 0 }) {
			fmt.Fprintln(w, "No forwarded port yet. "+noPortHint(p))
			return nil
		}
	}
	return s.SyncQbit(ctx, w)
}

// noPortHint says why the provider may not have forwarded a port.
func noPortHint(p vpnPlan) string {
	if p.provider.ID == "protonvpn" && p.kind == "wireguard" {
		return "Use a ProtonVPN WireGuard config created with NAT-PMP (port forwarding) on; P2P servers only."
	}
	return "Check that your " + p.provider.Name + " plan includes port forwarding."
}

// pending reports whether a service has stack changes not applied yet.
func (s *Service) pending(ctx context.Context, id string) (bool, error) {
	plan, err := s.stack.Plan(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(plan.Changes, func(c stack.Change) bool { return c.Service == id }), nil
}

// applyOrStart turns a service on, then applies its pending changes, or
// starts it if it has none and isn't running.
func (s *Service) applyOrStart(ctx context.Context, w io.Writer, id string) error {
	on := true
	if err := s.stack.UpdateService(ctx, id, &on, nil); err != nil {
		return err
	}
	if p, err := s.pending(ctx, id); err != nil {
		return err
	} else if p {
		run, err := s.stack.PrepareApply(ctx, []string{id})
		if err != nil {
			return err
		}
		return run(ctx, w)
	}
	if st, _, _ := s.containerState(ctx, id); st == "running" {
		return nil
	}
	// Recreated rather than started: a plain start fails for qBittorrent if
	// gluetun was replaced, and starting gluetun alone would leave qBittorrent
	// with no network.
	return s.stack.Recreate(ctx, w, id)
}

func (s *Service) checkVPN(ctx context.Context, w io.Writer, e *env) []Check {
	run := Check{ID: "running", Label: "Gluetun running", Fix: "deploy"}
	tunnel := Check{ID: "tunnel", Label: "VPN connected", Fix: "deploy"}
	ip := Check{ID: "exitip", Label: "Exit IP"}
	leak := Check{ID: "leak", Label: "No IP leak (exit IP differs from your own)"}
	pf := Check{ID: "portforward", Label: "Port forwarded"}
	srv := Check{ID: "server", Label: "Pinned server", Fix: "switch"}
	ks := s.killSwitchResult()
	p := s.plan(e)

	status, health, err := s.containerState(ctx, gluetun)
	switch {
	case err != nil:
		run.Status, run.Detail = Fail, "not deployed yet. Enter your VPN login above, then Connect."
	case status != "running":
		run.Status, run.Detail = Fail, status
	default:
		run.Status, run.Detail, run.Fix = OK, strings.TrimSpace("running "+health), ""
		if p, _ := s.pending(ctx, gluetun); p {
			run.Status, run.Fix = Warn, "deploy"
			run.Detail += ", but its settings changed since it was applied (e.g. a dockarr update). Connect applies them."
		}
	}
	if run.Status != OK {
		for _, c := range []*Check{&tunnel, &ip, &leak, &pf, &srv} {
			c.Status, c.Fix = Skip, ""
		}
		return []Check{run, tunnel, ip, leak, pf, srv, ks}
	}

	var st struct{ Status string }
	var exit exitIP
	switch {
	case s.control(ctx, "/v1/vpn/status", &st) != nil:
		tunnel.Status, tunnel.Detail = Fail, "the control server doesn't answer; is gluetun starting?"
	case st.Status != "running" || health != "healthy":
		tunnel.Status, tunnel.Detail = Fail, "VPN is "+st.Status+", container "+health+". Check the gluetun logs."
	default:
		tunnel.Status, tunnel.Detail, tunnel.Fix = OK, p.String(), ""
	}
	if err := s.control(ctx, "/v1/publicip/ip", &exit); err != nil || exit.IP == "" {
		ip.Status, ip.Detail = Fail, "unknown"
		leak.Status = Skip
	} else {
		ip.Status, ip.Detail = OK, strings.TrimRight(exit.IP+" · "+exit.City+", "+exit.Country, ", ")
		own, _, err := s.publicIP(ctx)
		switch {
		case err != nil:
			leak.Status, leak.Detail = Warn, "couldn't look up your own IP: "+err.Error()
		case own == exit.IP:
			leak.Status, leak.Detail = Fail, "traffic leaves with your own IP "+own
		default:
			leak.Status, leak.Detail = OK, "your own IP is "+own
		}
	}
	switch port := s.forwardedPort(ctx); {
	case !p.native():
		pf = manualPortCheck(pf, p)
	case port > 0:
		pf.Status, pf.Detail = OK, fmt.Sprintf("port %d", port)
	default:
		pf.Status, pf.Detail = Fail, "none. "+noPortHint(p)
	}
	if !p.provider.Servers {
		srv.Status, srv.Detail, srv.Fix = Skip, "your own server, so there's nothing to pin", ""
	} else if name := s.pinnedServer(ctx); name != "" {
		srv.Status, srv.Detail = OK, name+"; your exit IP stays the same across restarts. dockarr moves to another server only if this one keeps failing."
	} else {
		srv.Status, srv.Detail, srv.Fix = Warn, "none yet. dockarr pins the server within a minute or two of the VPN connecting.", ""
	}
	return []Check{run, tunnel, ip, leak, pf, srv, ks}
}

func (s *Service) killSwitchResult() Check {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.killSwitch.ID == "" {
		return Check{ID: "killswitch", Label: "Kill switch", Status: Skip, Detail: "not tested yet", Fix: "killswitch"}
	}
	return s.killSwitch
}

// testKillSwitch stops the tunnel, confirms nothing gets out, then reconnects.
func (s *Service) testKillSwitch(ctx context.Context, w io.Writer, e *env, _ Input) error {
	c := Check{ID: "killswitch", Label: "Kill switch", Fix: "killswitch"}
	defer func() {
		s.mu.Lock()
		s.killSwitch = c
		s.mu.Unlock()
	}()
	if !s.vpnUp(ctx) {
		c.Status, c.Detail = Fail, "connect the VPN first"
		return errors.New(c.Detail)
	}
	if p, _ := s.pending(ctx, gluetun); p {
		c.Status, c.Detail = Fail, "gluetun's settings changed since it was applied; Connect first"
		return errors.New(c.Detail)
	}
	fmt.Fprintln(w, "› 1/3 Stopping the VPN tunnel (torrents pause for a moment)")
	if err := s.setVPN(ctx, "stopped"); err != nil {
		c.Status, c.Detail = Fail, "couldn't stop the tunnel: "+err.Error()
		// It may still be stopping: always ask for it back.
		fmt.Fprintln(w, "› Starting the tunnel again")
		s.setVPN(ctx, "running")
		if !s.waitVPN(ctx, w, "the VPN to reconnect", 120*time.Second, func() bool { return s.vpnUp(ctx) }) {
			c.Detail += "; it didn't reconnect either, so use Connect"
		}
		return errors.New(c.Detail)
	}
	// Probe right away: gluetun's health monitor may restart the tunnel soon.
	fmt.Fprintln(w, "› 2/3 Trying to reach 1.1.1.1 with the tunnel down; this must fail")
	_, leakErr := s.inGluetun(ctx, "http://1.1.1.1", "-T", "5")
	if leakErr == nil {
		fmt.Fprintln(w, "  ✗ it got through")
	} else {
		fmt.Fprintln(w, "  ✓ blocked")
	}
	fmt.Fprintln(w, "› 3/3 Starting the tunnel again (gluetun's log follows)")
	s.setVPN(ctx, "running")
	up := s.waitVPN(ctx, w, "the VPN to reconnect", 120*time.Second, func() bool { return s.vpnUp(ctx) })
	switch {
	case leakErr == nil:
		c.Status, c.Detail = Fail, "traffic got out with the tunnel down. Don't use this setup for torrents."
	case !up:
		c.Status, c.Detail = Warn, "blocked traffic with the tunnel down, but didn't reconnect within 2 minutes; check gluetun"
	default:
		c.Status, c.Detail, c.Fix = OK, "with the tunnel down, nothing got out; reconnected", ""
	}
	fmt.Fprintf(w, "Kill switch: %s\n", c.Detail)
	return nil
}

// waitVPN waits like waitFor, meanwhile printing gluetun's new log lines and,
// every 10 seconds, how long it has waited, so the task visibly progresses.
func (s *Service) waitVPN(ctx context.Context, w io.Writer, what string, timeout time.Duration, fn func() bool) bool {
	start := time.Now()
	seen, said := start, start
	return s.waitFor(ctx, timeout, func() bool {
		if fn() {
			return true
		}
		now := time.Now()
		s.gluetunLogs(ctx, w, seen)
		seen = now
		if now.Sub(said) >= 10*time.Second {
			fmt.Fprintf(w, "› Still waiting for %s (%s of %s)\n", what, now.Sub(start).Round(time.Second), timeout)
			said = now
		}
		return false
	})
}

// gluetunLogs prints gluetun's log lines since t, without their timestamps,
// its start-up banner, or the control server's request lines (dockarr's own
// polling).
func (s *Service) gluetunLogs(ctx context.Context, w io.Writer, since time.Time) {
	out, err := s.docker.Run(ctx, nil, "logs", "--since", since.Format(time.RFC3339Nano), s.stack.Container(gluetun))
	if err != nil {
		return
	}
	for _, l := range strings.Split(out, "\n") {
		ts, rest, ok := strings.Cut(strings.TrimSpace(l), " ")
		if _, err := time.Parse(time.RFC3339, ts); !ok || err != nil || strings.Contains(rest, "[http server]") {
			continue
		}
		fmt.Fprintln(w, "  gluetun │ "+rest)
	}
}

// manualPortCheck reports the forwarded port of a provider that doesn't
// hand one out itself.
func manualPortCheck(c Check, p vpnPlan) Check {
	switch {
	case p.provider.PortForwarding == catalog.ForwardNone:
		c.Status, c.Detail = Skip, p.provider.Name+" doesn't forward ports, so peers can't connect in; downloads still work."
	case p.port > 0:
		c.Status, c.Detail = OK, fmt.Sprintf("port %d, the one you reserved; the VPN's firewall lets it in", p.port)
	default:
		c.Status, c.Detail = Skip, "none set. To let peers connect in, reserve a port with "+p.provider.Name+" and enter it in Gluetun's settings."
	}
	return c
}

// VPNStatus is gluetun's state right now, for the VPN step's live view.
type VPNStatus struct {
	Container string `json:"container" doc:"gluetun's container state and health, e.g. \"running healthy\", or \"not deployed\""`
	Tunnel    string `json:"tunnel,omitempty" doc:"The tunnel's state from gluetun: running, stopped, …"`
	ExitIP    string `json:"exitIp,omitempty"`
	Location  string `json:"location,omitempty" doc:"The exit IP's city and country"`
	Port      int    `json:"port,omitempty" doc:"The forwarded port, 0 if none"`
	Server    string `json:"server,omitempty" doc:"The pinned server, e.g. \"AU#354 · Brisbane, Australia\""`
	Provider  string `json:"provider,omitempty" doc:"The connection, e.g. \"WireGuard to ProtonVPN\""`
	// How it gets a forwarded port, so a missing one is shown as expected.
	Forwarding string `json:"forwarding,omitempty" enum:"native,manual,none"`
}

// pinnedServer describes the pinned server, or "" when none is pinned.
func (s *Service) pinnedServer(ctx context.Context) string {
	p, pinned, _ := s.pinSettings(ctx)
	if pinned == "" || !p.provider.Servers {
		return ""
	}
	list, _ := s.servers(p)
	if v, ok := findServer(list, byHostname(pinned)); ok {
		return v.String()
	}
	return pinned
}

// VPN reads gluetun's state. It only asks gluetun (no outside lookups), so
// it's cheap enough to poll.
func (s *Service) VPN(ctx context.Context) VPNStatus {
	status, health, err := s.containerState(ctx, gluetun)
	if err != nil {
		return VPNStatus{Container: "not deployed"}
	}
	v := VPNStatus{Container: strings.TrimSpace(status + " " + health), Server: s.pinnedServer(ctx)}
	if e, err := s.env(ctx); err == nil {
		p := s.plan(e)
		v.Provider, v.Forwarding = p.String(), p.provider.PortForwarding
		if !p.native() {
			v.Port = p.port
		}
	}
	if status != "running" {
		return v
	}
	var wg sync.WaitGroup
	var st struct{ Status string }
	var ip exitIP
	wg.Go(func() { s.control(ctx, "/v1/vpn/status", &st) })
	wg.Go(func() { s.control(ctx, "/v1/publicip/ip", &ip) })
	if v.Forwarding == catalog.ForwardNative {
		wg.Go(func() { v.Port = s.forwardedPort(ctx) })
	}
	wg.Wait()
	v.Tunnel, v.ExitIP = st.Status, ip.IP
	v.Location = strings.Trim(ip.City+", "+ip.Country, ", ")
	return v
}
