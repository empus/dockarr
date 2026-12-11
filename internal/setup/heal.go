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
// on its pinned server, keeps the apps that use it on gluetun's network,
// keeps qBittorrent on the VPN's interface and port, and asks the trackers
// again for stalled torrents. It reports whether qBittorrent's API answers.
func (s *Service) Heal(ctx context.Context, note Note) bool {
	s.healMu.Lock()
	defer s.healMu.Unlock()
	e, err := s.env(ctx)
	if err != nil {
		return false
	}
	p := s.plan(e)
	if st, _, err := s.containerState(ctx, gluetun); err != nil || st != "running" {
		return !p.qbit && s.qbitReady(ctx) // the VPN isn't deployed, or was stopped on purpose
	}
	v := s.VPN(ctx)
	s.healVPN(ctx, note, p, v)
	if s.routed(e, sab) {
		s.reattach(ctx, note, sab, "SABnzbd")
	}
	if !p.qbit {
		return s.qbitReady(ctx)
	}
	return s.healQbit(ctx, note, p, v)
}

// reattach recreates an app that shares gluetun's network when it lost it
// (gluetun restarted or was replaced). ok is false when the app isn't
// running, or couldn't be fixed.
func (s *Service) reattach(ctx context.Context, note Note, id, name string) (ok, recreated bool) {
	if s.isHeld(id) {
		return false, false // a backup stopped it
	}
	out, err := s.docker.Run(ctx, nil, "inspect", "-f", "{{.State.Status}}|{{.HostConfig.NetworkMode}}|{{.State.Error}}", s.stack.Container(id))
	if err != nil {
		return false, false // not deployed
	}
	f := strings.SplitN(strings.TrimSpace(out), "|", 3)
	for len(f) < 3 {
		f = append(f, "")
	}
	status, mode, startErr := f[0], f[1], f[2]
	gid, _ := s.docker.Run(ctx, nil, "inspect", "-f", "{{.Id}}", s.stack.Container(gluetun))
	var why string
	switch {
	case mode != "container:"+strings.TrimSpace(gid) && (status == "running" || startErr != ""):
		why = "was attached to a gluetun container that no longer exists, so it had no network"
	case status == "running" && !s.hasNetwork(ctx, id):
		why = "lost its network when gluetun restarted"
	case status != "running":
		return false, false // stopped on purpose
	}
	if why == "" {
		return true, false
	}
	if err := s.stack.Recreate(ctx, io.Discard, id); err != nil {
		note(name, why+"; recreating it failed: "+err.Error(), false)
		return false, false
	}
	note(name, why+"; recreated it on gluetun's network", true)
	return true, true
}

func (s *Service) healQbit(ctx context.Context, note Note, p vpnPlan, v VPNStatus) bool {
	ok, recreated := s.reattach(ctx, note, qbit, "qBittorrent")
	if !ok {
		return false
	}
	if recreated {
		if err := s.SyncQbit(ctx, io.Discard); err != nil {
			note("qBittorrent", err.Error(), false)
		}
	}

	up := p.healthy(v)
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
	var pr qbitPrefs
	if err != nil || json.Unmarshal(raw, &pr) != nil {
		return false
	}
	recovered := seen.Port != v.Port || seen.ExitIP != v.ExitIP
	if pr.Interface != vpnInterface || (v.Port > 0 && pr.ListenPort != v.Port) {
		if err := s.syncPort(ctx, io.Discard, nil, Input{}); err != nil {
			note("qBittorrent", "couldn't set its listen port: "+err.Error(), false)
		} else {
			note("qBittorrent", fmt.Sprintf("was listening on %s port %d; set it to the VPN's %s port %d", or(pr.Interface, "any interface"), pr.ListenPort, vpnInterface, v.Port), true)
			recovered = true
		}
	}
	s.reannounce(ctx, note, recovered)
	return true
}

// hasNetwork reports whether an app still has gluetun's network: a
// container that joined a gluetun which restarted is left with only lo.
func (s *Service) hasNetwork(ctx context.Context, id string) bool {
	_, err := s.docker.Run(ctx, nil, "exec", s.stack.Container(id), "cat", "/sys/class/net/eth0/operstate")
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
