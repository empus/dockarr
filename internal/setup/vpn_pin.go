package setup

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The VPN stays on one pinned server, so the exit IP doesn't change across
// restarts: private trackers refuse a torrent whose IP changes mid-download.
// dockarr pins the server the VPN first connects to, and moves to another
// only when the pinned one keeps failing or no longer fits the settings.
// gluetun switches live through its control server (no recreate, so
// qBittorrent keeps its network), and the choice is recorded in compose.yaml
// so the next recreate keeps it.

const (
	pinKey       = "server_hostname"
	failingFor   = 5 * time.Minute  // a pinned server failing this long is replaced
	rotateGap    = 15 * time.Minute // at most one automatic move per this
	avoidFailed  = 24 * time.Hour   // a server moved away from isn't picked again for this long
	serverIPsLog = 300              // gluetun log lines searched for the server it connected to
)

// vpnServer is one server in gluetun's server list. Some providers group
// servers by region instead of country.
type vpnServer struct {
	VPN         string   `json:"vpn"`
	Country     string   `json:"country"`
	Region      string   `json:"region"`
	City        string   `json:"city"`
	Name        string   `json:"server_name"`
	Hostname    string   `json:"hostname"`
	PortForward bool     `json:"port_forward"`
	IPs         []string `json:"ips"`
}

// place is the server's country, or its region.
func (v vpnServer) place() string { return cmp.Or(v.Country, v.Region) }

func (v vpnServer) String() string {
	where := strings.Trim(v.City+", "+v.place(), ", ")
	return strings.Trim(cmp.Or(v.Name, v.Hostname)+" · "+where, " ·")
}

// serverList caches gluetun's list of the provider's servers for the
// connection type (with port forwarding, when the provider gives it),
// re-reading it when gluetun updates the file or the VPN settings change.
type serverList struct {
	mod  time.Time
	key  string
	list []vpnServer
}

func (s *Service) servers(p vpnPlan) ([]vpnServer, error) {
	if !p.provider.Servers {
		return nil, errors.New("a custom server has no server list")
	}
	path := filepath.Join(s.stack.Paths().AppData, gluetun, "servers.json")
	fi, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("gluetun's server list: %w", err)
	}
	key := p.provider.ID + "|" + p.kind
	s.mu.Lock()
	defer s.mu.Unlock()
	if fi.ModTime().Equal(s.serverList.mod) && s.serverList.key == key {
		return s.serverList.list, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("gluetun's server list: %w", err)
	}
	var f map[string]struct{ Servers []vpnServer }
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("gluetun's server list: %w", err)
	}
	list := slices.DeleteFunc(f[p.provider.ID].Servers, func(v vpnServer) bool {
		return (v.VPN != "" && v.VPN != p.kind) || (p.native() && !v.PortForward) || v.Hostname == ""
	})
	s.serverList = serverList{fi.ModTime(), key, list}
	return list, nil
}

func findServer(list []vpnServer, match func(vpnServer) bool) (vpnServer, bool) {
	i := slices.IndexFunc(list, match)
	if i < 0 {
		return vpnServer{}, false
	}
	return list[i], true
}

func byHostname(h string) func(vpnServer) bool {
	return func(v vpnServer) bool { return strings.EqualFold(v.Hostname, h) }
}

// pinSettings returns the VPN's setup, the pinned server's hostname and the
// locations setting.
func (s *Service) pinSettings(ctx context.Context) (p vpnPlan, pinned string, countries []string) {
	e, err := s.env(ctx)
	if err != nil || e.cfg.Services[gluetun] == nil {
		return vpnPlan{}, "", nil
	}
	p = s.plan(e)
	v := e.cfg.Services[gluetun].Values
	for c := range strings.SplitSeq(v["server_countries"], ",") {
		if c = strings.TrimSpace(c); c != "" {
			countries = append(countries, c)
		}
	}
	return p, v[pinKey], countries
}

// connectedServer finds the server gluetun last connected to, from its log.
func (s *Service) connectedServer(ctx context.Context, p vpnPlan, list []vpnServer) (vpnServer, bool) {
	marker := "[wireguard] Connecting to "
	if p.kind == "openvpn" {
		marker = "link remote: [AF_INET]"
	}
	out, err := s.docker.Run(ctx, nil, "logs", "--tail", fmt.Sprint(serverIPsLog), s.stack.Container(gluetun))
	if err == nil && !strings.Contains(out, marker) {
		out, err = s.docker.Run(ctx, nil, "logs", s.stack.Container(gluetun)) // capped by the log options at 30 MB
	}
	i := strings.LastIndex(out, marker)
	if err != nil || i < 0 {
		return vpnServer{}, false
	}
	ip, _, _ := strings.Cut(out[i+len(marker):], ":")
	return findServer(list, func(v vpnServer) bool { return slices.Contains(v.IPs, ip) })
}

// liveHostnames returns the servers gluetun is pinned to right now.
func (s *Service) liveHostnames(ctx context.Context) ([]string, error) {
	var set struct {
		Provider struct {
			ServerSelection struct{ Hostnames []string } `json:"server_selection"`
		}
	}
	err := s.control(ctx, "/v1/vpn/settings", &set)
	return set.Provider.ServerSelection.Hostnames, err
}

// setLive moves gluetun to a server now. It reconnects; qBittorrent keeps its
// network, and gluetun's port command gives it the new forwarded port.
func (s *Service) setLive(ctx context.Context, hostname string) error {
	body, _ := json.Marshal(map[string]any{"provider": map[string]any{"server_selection": map[string]any{
		"hostnames": []string{hostname}, "countries": []string{}, "regions": []string{}}}})
	_, err := s.inGluetun(ctx, "http://127.0.0.1:8000/v1/vpn/settings", "-T", "90",
		"--method=PUT", "--header=Content-Type: application/json", "--body-data="+string(body))
	if err != nil {
		return fmt.Errorf("gluetun refused the server change (Connect once on the VPN step to update its access rules): %w", err)
	}
	return nil
}

// pin saves the pinned server and records it in compose.yaml, which gluetun
// already uses (or was just moved to), so it isn't shown as a pending change.
func (s *Service) pin(ctx context.Context, v vpnServer) error {
	if err := s.stack.UpdateService(ctx, gluetun, nil, map[string]string{pinKey: v.Hostname}); err != nil {
		return err
	}
	return s.stack.Record(ctx, gluetun, "SERVER_HOSTNAMES", "SERVER_COUNTRIES", "SERVER_REGIONS")
}

// pickServer chooses where to move: a server in the locations setting, or
// else in the current server's country or region (anywhere if none is left),
// preferring the same city; not the current one or one that failed recently.
func pickServer(list []vpnServer, from vpnServer, countries []string, failed map[string]time.Time) (vpnServer, bool) {
	ok := func(v vpnServer) bool {
		t, bad := failed[v.Hostname]
		return v.Hostname != from.Hostname && (!bad || time.Since(t) > avoidFailed)
	}
	inCountries := func(v vpnServer) bool {
		if len(countries) > 0 {
			return slices.ContainsFunc(countries, func(c string) bool { return strings.EqualFold(c, v.place()) })
		}
		return from.place() == "" || v.place() == from.place()
	}
	pick := func(match func(vpnServer) bool) (vpnServer, bool) {
		var c []vpnServer
		for _, v := range list {
			if ok(v) && match(v) {
				c = append(c, v)
			}
		}
		if len(c) == 0 {
			return vpnServer{}, false
		}
		return c[rand.IntN(len(c))], true
	}
	if v, found := pick(func(v vpnServer) bool { return inCountries(v) && v.City == from.City }); found {
		return v, true
	}
	if v, found := pick(inCountries); found {
		return v, true
	}
	if len(countries) > 0 {
		return vpnServer{}, false // never leave the countries the user chose
	}
	return pick(func(vpnServer) bool { return true })
}

// moveServer moves the VPN off from (the pinned or connected server).
func (s *Service) moveServer(ctx context.Context, list []vpnServer, from vpnServer, countries []string) (vpnServer, error) {
	s.mu.Lock()
	if s.failedServers == nil {
		s.failedServers = map[string]time.Time{}
	}
	if from.Hostname != "" {
		s.failedServers[from.Hostname] = time.Now()
	}
	next, ok := pickServer(list, from, countries, s.failedServers)
	s.mu.Unlock()
	if !ok {
		where := strings.Join(countries, ", ")
		if where == "" {
			where = "any location"
		}
		return vpnServer{}, errors.New("no other server to move to in " + where)
	}
	if err := s.setLive(ctx, next.Hostname); err != nil {
		return vpnServer{}, err
	}
	if err := s.pin(ctx, next); err != nil {
		return next, fmt.Errorf("moved to %s, but couldn't save it: %w", next, err)
	}
	return next, nil
}

// switchServer is the VPN step's "Switch server" action.
func (s *Service) switchServer(ctx context.Context, w io.Writer, _ *env, _ Input) error {
	s.healMu.Lock()
	defer s.healMu.Unlock()
	p, pinned, countries := s.pinSettings(ctx)
	if !p.provider.Servers {
		return &InputError{"a custom server can't be switched here; change it in Gluetun's settings"}
	}
	list, err := s.servers(p)
	if err != nil {
		return err
	}
	from, ok := findServer(list, byHostname(pinned))
	if !ok {
		from, _ = s.connectedServer(ctx, p, list)
	}
	fmt.Fprintf(w, "› Moving the VPN off %s\n", strings.TrimSpace(from.String()+" "+pinned))
	next, err := s.moveServer(ctx, list, from, countries)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "› Pinned %s (%s). Waiting for the tunnel\n", next, next.Hostname)
	if !s.waitVPN(ctx, w, "the VPN on the new server", 2*time.Minute, func() bool { return s.vpnUp(ctx) && (!p.native() || s.forwardedPort(ctx) > 0) }) {
		return errors.New("the new server didn't connect within 2 minutes; Switch server again to try another")
	}
	return s.SyncQbit(ctx, w)
}

// vpnBadSinceClock is when the VPN stopped working, as a time of day, which
// stays the same while it's down.
func (s *Service) vpnBadSinceClock() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.vpnBadSince.Format("15:04")
}

// healVPN pins the server once the VPN works, and moves to another when the
// pinned one keeps failing or no longer fits the settings.
func (s *Service) healVPN(ctx context.Context, note Note, p vpnPlan, v VPNStatus) {
	healthy := p.healthy(v)
	// A problem it reported is closed once the VPN works again; each note
	// says the same while the problem lasts, so it's sent once.
	inner := note
	note = func(app, msg string, ok bool) {
		s.mu.Lock()
		s.vpnTold = s.vpnTold || !ok
		s.mu.Unlock()
		inner(app, msg, ok)
	}
	s.mu.Lock()
	told := s.vpnTold
	if healthy && told {
		s.vpnTold = false
	}
	s.mu.Unlock()
	if healthy && told {
		inner("VPN", "Working again: the tunnel is up.", true)
	}
	s.mu.Lock()
	if healthy {
		s.vpnBadSince = time.Time{}
	} else if s.vpnBadSince.IsZero() {
		s.vpnBadSince = time.Now()
	}
	badFor := time.Duration(0)
	if !s.vpnBadSince.IsZero() {
		badFor = time.Since(s.vpnBadSince)
	}
	moved := s.lastMove
	s.mu.Unlock()

	_, pinned, countries := s.pinSettings(ctx)
	list, err := s.servers(p)
	if err != nil {
		return
	}
	if pinned == "" {
		cur, ok := s.connectedServer(ctx, p, list)
		if !healthy || !ok {
			return
		}
		if err := s.pin(ctx, cur); err != nil {
			note("VPN", "couldn't pin the server: "+err.Error(), false)
			return
		}
		if err := s.setLive(ctx, cur.Hostname); err != nil {
			note("VPN", "Pinned "+cur.String()+" for the next restart, but "+err.Error(), false)
			return
		}
		note("VPN", "Pinned the VPN to "+cur.String()+", so your exit IP stays the same across restarts", true)
		return
	}

	cur, known := findServer(list, byHostname(pinned))
	var why string
	switch {
	case !known:
		why = pinned + " is no longer in gluetun's list of " + p.provider.Name + " servers"
		if p.native() {
			why = pinned + " is no longer in gluetun's list of port-forwarding servers"
		}
	case len(countries) > 0 && !slices.ContainsFunc(countries, func(c string) bool { return strings.EqualFold(c, cur.place()) }):
		why = cur.String() + " isn't in your server locations (" + strings.Join(countries, ", ") + ")"
	case badFor >= failingFor && p.native():
		why = fmt.Sprintf("%s has had no working tunnel or forwarded port since %s", cur, s.vpnBadSinceClock())
	case badFor >= failingFor:
		why = fmt.Sprintf("%s has had no working tunnel since %s", cur, s.vpnBadSinceClock())
	}
	if why == "" {
		// gluetun restarted with an older setting: put it back on the pinned server.
		if live, err := s.liveHostnames(ctx); err == nil && !slices.Equal(live, []string{pinned}) {
			if err := s.setLive(ctx, pinned); err != nil {
				note("VPN", err.Error(), false)
			} else {
				note("VPN", "Moved the VPN back to its pinned server "+cur.String(), true)
			}
		}
		return
	}
	if time.Since(moved) < rotateGap {
		return
	}
	if _, _, err := s.publicIP(ctx); err != nil {
		note("VPN", why+", but this machine can't reach the internet either, so dockarr isn't changing server", false)
		return
	}
	s.mu.Lock()
	s.lastMove = time.Now()
	s.mu.Unlock()
	next, err := s.moveServer(ctx, list, cur, countries)
	if err != nil {
		note("VPN", why+"; "+err.Error(), false)
		return
	}
	s.mu.Lock()
	s.vpnBadSince = time.Time{}
	s.mu.Unlock()
	note("VPN", fmt.Sprintf("Moved the VPN from %s to %s: %s. Your exit IP changed.", cur, next, why), true)
}
