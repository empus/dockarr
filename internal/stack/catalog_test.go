package stack

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/catalog"
)

// TestRealCatalogRenders renders the shipped catalog with its defaults.
// Run with -v to print the compose file.
func TestRealCatalogRenders(t *testing.T) {
	m, _, _ := setup(t)
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	m.cat = cat
	ctx := context.Background()
	p := plan(t, m)
	// The missing WireGuard key, the app login for every app that uses it,
	// and Tautulli's Plex server.
	got := map[string]bool{}
	for _, is := range p.Issues {
		got[is.Service] = true
	}
	if len(p.Issues) != 11 || !got["gluetun"] || !got["qbittorrent"] || !got["sonarr"] || !got["bazarr"] || !got["tautulli"] {
		t.Fatalf("default issues = %+v", p.Issues)
	}
	m.UpdateService(ctx, "gluetun", nil, map[string]string{"wireguard_private_key": "wgkey="})
	m.UpdateGlobal(ctx, map[string]string{"app_password": "pw", "plex_token": "plextoken", "plex_host": "192.168.1.5"})
	cfg, _ := m.Config(ctx)
	r := Render(cat, cfg, m.paths)
	if len(r.Issues) != 0 {
		t.Fatalf("issues = %+v", r.Issues)
	}
	out := string(r.File.Marshal())
	cfg, _ = m.Config(ctx)
	if key := cfg.Services["sonarr"].Values["api_key"]; key == "" || strings.Contains(out, key) || !strings.Contains(string(r.Secrets["unpackerr"]), key) {
		t.Error("Sonarr's API key must reach Unpackerr's env file and stay out of compose.yaml")
	}
	for _, want := range []string{
		`\"listen_port\":{{PORT}}`, // gluetun placeholder survives templating
		"8080:8080/tcp",            // qBittorrent's UI published by gluetun
		"RECYCLARR_API_KEY",        // generated secret lives in recyclarr's env file
		"SONARR__AUTH__APIKEY",     // Sonarr's key, in its env file
		"UN_SONARR_0_API_KEY",      // and Unpackerr's, taken from Sonarr's settings
	} {
		if !strings.Contains(out+string(r.Secrets["recyclarr"])+string(r.Secrets["sonarr"])+string(r.Secrets["unpackerr"]), want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out, "wgkey=") || strings.Contains(out, "plextoken") {
		t.Error("secret in compose file")
	}
	if env := string(r.Secrets["tautulli"]); !strings.Contains(env, "TAUTULLI_HTTP_PASSWORD='PBKDF2$sha256$") || strings.Contains(env, "=pw\n") {
		t.Errorf("Tautulli's password must be hashed:\n%s", env)
	}
	if f := string(r.Files["recyclarr"]["recyclarr.yml"]); !strings.Contains(f, "72dae194fc92bf828f32cde7744e51a1") || !strings.Contains(f, "api_key: !env_var RADARR_API_KEY") {
		t.Errorf("recyclarr.yml:\n%s", f)
	}
	if testing.Verbose() {
		os.Stdout.Write(r.File.Marshal())
	}
}
