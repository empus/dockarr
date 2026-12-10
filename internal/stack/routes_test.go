package stack

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/empus/dockarr/internal/catalog"
)

// Traefik serves every enabled web app on its subdomain, except Seerr while
// the tunnel publishes it, plus dockarr and an existing Plex server.
func TestTraefikRoutes(t *testing.T) {
	m, _, _ := setup(t)
	cat, _ := catalog.Load()
	m.cat = cat
	m.paths.Self = "http://host.docker.internal:8484"
	ctx := context.Background()
	on := true
	for _, id := range []string{"traefik", "cloudflared"} {
		m.UpdateService(ctx, id, &on, nil)
	}
	m.UpdateService(ctx, "sonarr", nil, map[string]string{catalog.SubdomainKey: "tv"})
	m.UpdateGlobal(ctx, map[string]string{"domain": "example.com", "plex_host": "192.168.1.5", "cloudflare_api_token": "cftoken"})
	cfg, _ := m.Config(ctx)
	r := Render(cat, cfg, m.paths)
	raw := r.Files["traefik"]["dynamic/dockarr.yml"]
	var dyn struct {
		HTTP struct {
			Routers map[string]struct {
				Rule        string
				Middlewares []string
			}
			Services map[string]struct {
				LoadBalancer struct{ Servers []struct{ URL string } } `yaml:"loadBalancer"`
			}
		}
	}
	if err := yaml.Unmarshal(raw, &dyn); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	want := map[string]string{
		"sonarr":      "Host(`tv.example.com`)|http://sonarr:8989",
		"qbittorrent": "Host(`qbittorrent.example.com`)|http://gluetun:8080",
		"qbit_manage": "Host(`qbitmanage.example.com`)|http://qbit_manage:8181",
		"dockarr":     "Host(`dockarr.example.com`)|http://host.docker.internal:8484",
		"plex":        "Host(`plex.example.com`)|http://192.168.1.5:32400",
	}
	for id, w := range want {
		got := dyn.HTTP.Routers[id].Rule
		if s := dyn.HTTP.Services[id].LoadBalancer.Servers; len(s) == 1 {
			got += "|" + s[0].URL
		}
		if got != w {
			t.Errorf("%s: got %q, want %q", id, got, w)
		}
	}
	// Only dockarr's route carries the proxy key, read by Traefik from its
	// environment (the secrets file), never written into the file itself.
	if mw := dyn.HTTP.Routers["dockarr"].Middlewares; !slices.Equal(mw, []string{"dockarr-proxy"}) || len(dyn.HTTP.Routers["sonarr"].Middlewares) > 0 {
		t.Errorf("middlewares: dockarr %v, sonarr %v", mw, dyn.HTTP.Routers["sonarr"].Middlewares)
	}
	key := cfg.Services["traefik"].Values["proxy_key"]
	if len(key) != 32 || strings.Contains(string(raw), key) || !strings.Contains(string(raw), `X-Dockarr-Proxy: '{{ env "DOCKARR_PROXY_KEY" }}'`) {
		t.Errorf("proxy key %q in the file:\n%s", key, raw)
	}
	if !strings.Contains(string(r.Secrets["traefik"]), "DOCKARR_PROXY_KEY='"+key+"'") {
		t.Error("the proxy key isn't in Traefik's secrets file")
	}
	if os.Getenv("DUMP_TRAEFIK") != "" {
		os.WriteFile(os.Getenv("DUMP_TRAEFIK"), raw, 0o644)
	}
	if _, ok := dyn.HTTP.Routers["seerr"]; ok {
		t.Error("Seerr is published through the tunnel, not Traefik")
	}
	if env := r.File.Services["traefik"].Environment; env["TRAEFIK_ENTRYPOINTS_WEBSECURE_HTTP_TLS_DOMAINS_0_SANS"] != "*.example.com" {
		t.Errorf("wildcard = %q", env["TRAEFIK_ENTRYPOINTS_WEBSECURE_HTTP_TLS_DOMAINS_0_SANS"])
	}
	if !strings.Contains(string(r.Secrets["traefik"]), "CF_DNS_API_TOKEN") {
		t.Error("the Cloudflare token belongs in Traefik's env file")
	}
}

// Plex in the stack runs on the host's network, reads the share read-only,
// and Traefik reaches it through the host.
func TestPlexOnHostNetwork(t *testing.T) {
	m, _, _ := setup(t)
	cat, _ := catalog.Load()
	m.cat = cat
	ctx := context.Background()
	on := true
	m.UpdateService(ctx, "plex", &on, map[string]string{"claim_token": "claim-x"})
	m.UpdateGlobal(ctx, map[string]string{"domain": "example.com", "plex_host": "192.168.1.5"})
	cfg, _ := m.Config(ctx)
	r := Render(cat, cfg, m.paths)
	p := r.File.Services["plex"]
	if p.NetworkMode != "host" || len(p.Ports) != 0 || !strings.HasSuffix(p.Volumes[1], ":/data:ro") {
		t.Errorf("plex = %+v", p)
	}
	if strings.Contains(string(r.File.Marshal()), "claim-x") || !strings.Contains(string(r.Secrets["plex"]), "PLEX_CLAIM") {
		t.Error("the claim token belongs in Plex's env file")
	}
	for _, rt := range Routes(cat, cfg, m.paths) {
		if rt.ID == "plex" && rt.URL != "http://host.docker.internal:32400" {
			t.Errorf("plex route = %+v", rt)
		}
	}

	// In Docker Desktop's VM, the host's network isn't the Mac's: Plex
	// publishes its port instead.
	vm := m.paths
	vm.NoHostNetwork = true
	if p := Render(cat, cfg, vm).File.Services["plex"]; p.NetworkMode != "" || !slices.Contains(p.Ports, "32400:32400/tcp") {
		t.Errorf("plex in a VM = %+v", p)
	}
}
