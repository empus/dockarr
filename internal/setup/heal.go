package setup

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Note reports what a self-heal round did: the app, a message, and whether
// it worked (false means it needs the user).
type Note func(app, msg string, ok bool)

// reannounceEvery is how often dockarr asks the trackers again for a torrent
// with no working tracker while the VPN works; a VPN recovery asks at once.
const reannounceEvery = 30 * time.Minute

// Heal is the VPN and qBittorrent part of the self-heal job: it keeps the VPN
// on its pinned server, keeps qBittorrent on gluetun's network and the VPN's
// interface and port, and asks the trackers again for stalled torrents. It
// reports whether qBittorrent's API answers.
func (s *Service) Heal(ctx context.Context, note Note) bool {
	s.healMu.Lock()
	defer s.healMu.Unlock()
	if st, _, err := s.containerState(ctx, gluetun); err != nil || st != "running" {
		return false // not deployed, or stopped on purpose
	}
	v := s.VPN(ctx)
	s.healVPN(ctx, note, v)
	return s.healQbit(ctx, note, v)
}

func (s *Service) healQbit(ctx context.Context, note Note, v VPNStatus) bool {
	out, err := s.docker.Run(ctx, nil, "inspect", "-f", "{{.State.Status}}|{{.HostConfig.NetworkMode}}|{{.State.Error}}", qbit)
	if err != nil {
		return false // not deployed
	}
	f := strings.SplitN(strings.TrimSpace(out), "|", 3)
	for len(f) < 3 {
		f = append(f, "")
	}
	status, mode, startErr := f[0], f[1], f[2]
	gid, _ := s.docker.Run(ctx, nil, "inspect", "-f", "{{.Id}}", gluetun)
	var why string
	switch {
	case mode != "container:"+strings.TrimSpace(gid) && (status == "running" || startErr != ""):
		why = "was attached to a gluetun container that no longer exists, so it had no network"
	case status == "running" && !s.hasNetwork(ctx):
		why = "lost its network when gluetun restarted"
	case status != "running":
		return false // stopped on purpose
	}
	if why != "" {
		if err := s.stack.Recreate(ctx, io.Discard, qbit); err != nil {
			note("qBittorrent", why+"; recreating it failed: "+err.Error(), false)
			return false
		}
		note("qBittorrent", why+"; recreated it on gluetun's network", true)
		if err := s.SyncQbit(ctx, io.Discard); err != nil {
			note("qBittorrent", err.Error(), false)
		}
	}

	up := v.Tunnel == "running" && v.Port > 0
	s.mu.Lock()
	seen := s.vpnSeen
	if up {
		s.vpnSeen = v
	} else {
		s.vpnSeen = VPNStatus{}
	}
	s.mu.Unlock()
	if !up {
		return s.qbitReady(ctx)
	}
	raw, err := s.qbitAPI(ctx, "app/preferences")
	var p qbitPrefs
	if err != nil || json.Unmarshal(raw, &p) != nil {
		return false
	}
	recovered := seen.Port != v.Port || seen.ExitIP != v.ExitIP
	if p.Interface != vpnInterface || p.ListenPort != v.Port {
		if err := s.syncPort(ctx, io.Discard, nil, Input{}); err != nil {
			note("qBittorrent", "couldn't set its listen port: "+err.Error(), false)
		} else {
			note("qBittorrent", fmt.Sprintf("was listening on %s port %d; set it to the VPN's %s port %d", or(p.Interface, "any interface"), p.ListenPort, vpnInterface, v.Port), true)
			recovered = true
		}
	}
	s.reannounce(ctx, note, recovered)
	return true
}

// hasNetwork reports whether qBittorrent still has gluetun's network: a
// container that joined a gluetun which restarted is left with only lo.
func (s *Service) hasNetwork(ctx context.Context) bool {
	_, err := s.docker.Run(ctx, nil, "exec", qbit, "cat", "/sys/class/net/eth0/operstate")
	return err == nil
}

// reannounce asks the trackers again for active torrents that have no
// working tracker: qBittorrent backs off from a tracker it couldn't reach,
// e.g. during a VPN blip, and may wait a long time before trying again. All
// of them after a VPN recovery, otherwise each at most every 30 minutes, so
// trackers that refuse a torrent aren't pestered.
func (s *Service) reannounce(ctx context.Context, note Note, all bool) {
	raw, err := s.qbitAPI(ctx, "torrents/info")
	var list []struct{ Hash, Name, State, Tracker string }
	if err != nil || json.Unmarshal(raw, &list) != nil {
		return
	}
	active := []string{"downloading", "forcedDL", "stalledDL", "metaDL", "uploading", "forcedUP", "stalledUP"}
	var hashes, names []string
	s.mu.Lock()
	if s.announced == nil {
		s.announced = map[string]time.Time{}
	}
	for _, t := range list {
		if t.Tracker != "" || !slices.Contains(active, t.State) {
			continue
		}
		if !all && time.Since(s.announced[t.Hash]) < reannounceEvery {
			continue
		}
		s.announced[t.Hash] = time.Now()
		hashes, names = append(hashes, t.Hash), append(names, t.Name)
	}
	s.mu.Unlock()
	if len(hashes) == 0 {
		return
	}
	if _, err := s.qbitAPI(ctx, "torrents/reannounce", "--post-data=hashes="+url.QueryEscape(strings.Join(hashes, "|"))); err != nil {
		note("qBittorrent", "couldn't ask the trackers again: "+err.Error(), false)
		return
	}
	if len(names) > 3 {
		names = append(names[:3], fmt.Sprintf("and %d more", len(names)-3))
	}
	note("qBittorrent", "Asked the trackers again for torrents with no working tracker: "+strings.Join(names, ", "), true)
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
