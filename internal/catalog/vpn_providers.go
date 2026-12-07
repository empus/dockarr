package catalog

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"go.yaml.in/yaml/v3"
)

// The settings of a VPN service (gluetun) that choose its provider and
// connection type. VPNProvider's fields describe the chosen provider.
const (
	VPNProviderKey = "vpn_provider"
	VPNTypeKey     = "vpn_type"
)

// Port forwarding, which lets peers reach the torrent client through the
// VPN: native is requested from the provider by gluetun, manual is a port
// the user reserves in their provider's account, none isn't offered.
const (
	ForwardNative = "native"
	ForwardManual = "manual"
	ForwardNone   = "none"
)

// VPNProvider is one VPN provider gluetun connects to (vpn_providers.yaml).
type VPNProvider struct {
	ID             string   `yaml:"id" json:"id" doc:"gluetun's name for it, e.g. protonvpn"`
	Name           string   `yaml:"name" json:"name"`
	Types          []string `yaml:"types" json:"types" doc:"Connection types it supports: wireguard, openvpn"`
	PortForwarding string   `yaml:"port_forwarding" json:"portForwarding" enum:"native,manual,none"`
	Locations      string   `yaml:"locations" json:"locations" enum:"countries,regions,none" doc:"How servers are chosen by place"`
	Servers        bool     `yaml:"servers" json:"servers" doc:"gluetun lists its servers, so dockarr can pin one"`
	URL            string   `yaml:"url" json:"url,omitempty" doc:"Where to get the login or WireGuard config"`
	Help           string   `yaml:"help" json:"help,omitempty"`
}

// HasType reports whether the provider supports a connection type.
func (p VPNProvider) HasType(t string) bool { return slices.Contains(p.Types, t) }

// VPNProvider returns a VPN provider by ID.
func (c *Catalog) VPNProvider(id string) (VPNProvider, bool) {
	i := slices.IndexFunc(c.VPNProviders, func(p VPNProvider) bool { return p.ID == id })
	if i < 0 {
		return VPNProvider{}, false
	}
	return c.VPNProviders[i], true
}

func loadProviders(fsys fs.FS) ([]VPNProvider, error) {
	raw, err := fs.ReadFile(fsys, "vpn_providers.yaml")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []VPNProvider
	dec := yaml.NewDecoder(bytesReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("vpn_providers.yaml: %w", err)
	}
	for _, p := range out {
		bad := p.ID == "" || p.Name == "" || len(p.Types) == 0 ||
			!slices.Contains([]string{ForwardNative, ForwardManual, ForwardNone}, p.PortForwarding) ||
			!slices.Contains([]string{"countries", "regions", "none"}, p.Locations)
		for _, t := range p.Types {
			bad = bad || (t != "wireguard" && t != "openvpn")
		}
		if bad {
			return nil, fmt.Errorf("vpn_providers.yaml: invalid provider %q", p.ID)
		}
	}
	return out, nil
}

// checkProviders makes sure a VPN service offers only known providers.
func (c *Catalog) checkProviders(m *Manifest) error {
	s, ok := m.Setting(VPNProviderKey)
	if !ok {
		return nil
	}
	for _, id := range s.Options {
		if _, ok := c.VPNProvider(id); !ok {
			return fmt.Errorf("unknown VPN provider %q", id)
		}
	}
	return nil
}
