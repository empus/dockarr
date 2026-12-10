package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/config"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/stack"
)

// Without DOCKARR_URL, passkeys use dockarr's name on the domain while
// Traefik serves it, and follow it when it changes. DOCKARR_URL wins.
func TestPasskeyOriginFromDomain(t *testing.T) {
	st := openStore(t)
	cat, _ := catalog.Load()
	dir := t.TempDir()
	box, _ := secrets.Open(filepath.Join(dir, "secret.key"))
	mgr := stack.NewManager(st, box, cat, stack.Paths{Dir: filepath.Join(dir, "stack"), AppData: filepath.Join(dir, "appdata")}, echoRunner{})
	ctx := context.Background()
	tc := newTestClient(t, New(Deps{Store: st, Stack: mgr}).Handler())
	status := func() (bool, string) {
		var s struct {
			Passkeys      bool
			PasskeyOrigin string
		}
		json.Unmarshal(tc.call("GET", "/api/auth/status", nil, 200), &s)
		return s.Passkeys, s.PasskeyOrigin
	}

	if on, origin := status(); on || origin != "" {
		t.Errorf("no domain: passkeys %v at %q, want off", on, origin)
	}
	tc.call("POST", "/api/auth/passkey/begin", nil, 503)

	mgr.UpdateGlobal(ctx, map[string]string{"domain": "example.com"})
	if on, _ := status(); on {
		t.Error("a domain without Traefik turned passkeys on")
	}
	yes := true
	mgr.UpdateService(ctx, "traefik", &yes, nil)
	if on, origin := status(); !on || origin != "https://dockarr.example.com" {
		t.Errorf("with the domain and Traefik: passkeys %v at %q", on, origin)
	}
	tc.call("POST", "/api/auth/passkey/begin", nil, 200)

	mgr.UpdateGlobal(ctx, map[string]string{"dockarr_subdomain": "console"})
	if _, origin := status(); origin != "https://console.example.com" {
		t.Errorf("after renaming: origin %q", origin)
	}

	s := New(Deps{Store: st, Stack: mgr, Config: config.Config{URL: "https://dockarr.lan:8484"}})
	if got := s.passkeyOrigin(ctx); got != "https://dockarr.lan:8484" {
		t.Errorf("DOCKARR_URL set: origin %q", got)
	}
}
