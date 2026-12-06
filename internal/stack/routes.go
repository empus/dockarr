package stack

import (
	"cmp"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/empus/dockarr/internal/catalog"
)

// TunnelService is the service that publishes Public apps to the internet.
const TunnelService = "cloudflared"

// Route is a web app's name on the domain and where it's served from.
type Route struct {
	ID     string // service ID, or "dockarr"
	Name   string
	Host   string // e.g. sonarr.example.com
	URL    string // the app as the stack's containers reach it, e.g. http://sonarr:8989
	Public bool   // published through the Cloudflare tunnel instead of on the LAN
}

// Routes lists the web apps' names on the configured domain: every enabled
// service with a web UI, dockarr itself, and an existing Plex server outside
// the stack. It's empty when no domain is set.
func Routes(cat *catalog.Catalog, cfg *Config, p Paths) []Route {
	domain := cfg.Global["domain"]
	if domain == "" {
		return nil
	}
	enabled := func(id string) bool { s, ok := cfg.Services[id]; return ok && s.Enabled }
	var out []Route
	seen := map[string]bool{}
	add := func(id, name, sub, url string, public bool) {
		if sub = strings.ToLower(strings.TrimSpace(sub)); sub != "" && !seen[sub] {
			seen[sub] = true
			out = append(out, Route{ID: id, Name: name, Host: sub + "." + domain, URL: url, Public: public})
		}
	}
	for i := range cat.Services {
		mf := &cat.Services[i]
		if mf.WebPort > 0 && enabled(mf.ID) {
			v := cfg.Services[mf.ID].Values
			for _, sub := range append([]string{v[catalog.SubdomainKey]}, strings.Split(v[catalog.AliasesKey], ",")...) {
				add(mf.ID, mf.Name, sub, InternalURL(mf), mf.Public && enabled(TunnelService))
			}
		}
	}
	if p.Self != "" {
		add("dockarr", "dockarr", cfg.Global["dockarr_subdomain"], p.Self, false)
	}
	if h := cfg.Global["plex_host"]; h != "" && !enabled("plex") {
		add("plex", "Plex", cfg.Global["plex_subdomain"], "http://"+net.JoinHostPort(h, cmp.Or(cfg.Global["plex_port"], "32400")), false)
	}
	return out
}

// InternalURL is how the stack's containers reach a service's web UI: by
// name on the stack network, at the owner's name for a shared network (e.g.
// qBittorrent at gluetun), or through the host for one on the host network.
func InternalURL(mf *catalog.Manifest) string {
	name := mf.ID
	switch {
	case mf.Network != "":
		name = mf.Network
	case mf.HostNetwork:
		name = "host.docker.internal"
	}
	return fmt.Sprintf("http://%s", net.JoinHostPort(name, strconv.Itoa(mf.WebPort)))
}
