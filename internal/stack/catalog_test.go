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
	if len(p.Issues) != 2 || p.Issues[0].Service != "gluetun" || p.Issues[1].Service != "qbittorrent" {
		t.Fatalf("default issues = %+v (want the missing WireGuard key and qBittorrent password)", p.Issues)
	}
	m.UpdateService(ctx, "gluetun", nil, map[string]string{"wireguard_private_key": "wgkey="})
	m.UpdateService(ctx, "qbittorrent", nil, map[string]string{"web_password": "pw"})
	cfg, _ := m.Config(ctx)
	r := Render(cat, cfg, m.paths)
	if len(r.Issues) != 0 {
		t.Fatalf("issues = %+v", r.Issues)
	}
	out := string(r.File.Marshal())
	for _, want := range []string{
		`\"listen_port\":{{PORT}}`, // gluetun placeholder survives templating
		"8080:8080/tcp",            // qBittorrent's UI published by gluetun
		"RECYCLARR_API_KEY",        // generated secret lives in recyclarr's env file
	} {
		if !strings.Contains(out+string(r.Secrets["recyclarr"]), want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out, "wgkey=") {
		t.Error("secret in compose file")
	}
	if testing.Verbose() {
		os.Stdout.Write(r.File.Marshal())
	}
}
