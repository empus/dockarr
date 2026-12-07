package stack

import (
	"fmt"
	"net"
	"slices"
	"strconv"

	"github.com/empus/dockarr/internal/catalog"
)

// Routing apps through the VPN. A service with a VPN (catalog.Manifest.VPN)
// shares the VPN service's network while its "vpn" setting is on, so all its
// traffic goes through the tunnel and stops when the tunnel does.

// Routed reports whether a service is set to use its VPN.
func Routed(mf *catalog.Manifest, cfg *Config) bool {
	return mf.VPN != "" && cfg.Services[mf.ID].Values[catalog.VPNKey] == "true"
}

// NetworkOf returns the service whose network a service shares, if any.
func NetworkOf(mf *catalog.Manifest, cfg *Config) string {
	if Routed(mf, cfg) {
		return mf.VPN
	}
	return mf.Network
}

// RequiresOf returns the services a service needs, including its VPN while
// it's routed through it, so a routed app never runs without the tunnel.
func RequiresOf(mf *catalog.Manifest, cfg *Config) []string {
	out := append([]string{}, mf.Requires...)
	if n := NetworkOf(mf, cfg); n != "" && !slices.Contains(out, n) {
		out = append(out, n)
	}
	return out
}

// WebPortOf returns the port a service's web UI listens on inside its
// container, which can differ inside the VPN, where it shares the network
// with the other routed apps.
func WebPortOf(mf *catalog.Manifest, cfg *Config) int {
	if mf.VPNPort != 0 && Routed(mf, cfg) {
		return mf.VPNPort
	}
	return mf.WebPort
}

// InternalURL is how the stack's containers reach a service's web UI: by
// name on the stack network, at the owner's name for a shared network (e.g.
// qBittorrent at gluetun), or through the host for one on the host network.
func InternalURL(mf *catalog.Manifest, cfg *Config) string {
	name := mf.ID
	switch n := NetworkOf(mf, cfg); {
	case n != "":
		name = n
	case mf.HostNetwork:
		name = "host.docker.internal"
	}
	return fmt.Sprintf("http://%s", net.JoinHostPort(name, strconv.Itoa(WebPortOf(mf, cfg))))
}
