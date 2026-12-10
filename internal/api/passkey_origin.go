package api

import (
	"context"
	"log/slog"
	"sync"

	"github.com/empus/dockarr/internal/auth"
)

// derivedPasskeys holds the passkey setup for the address dockarr works out
// from its domain settings.
type derivedPasskeys struct {
	mu       sync.Mutex
	origin   string
	passkeys *auth.Passkeys
}

// passkeyOrigin is the HTTPS address passkeys are bound to: DOCKARR_URL when
// set, else dockarr's name on the domain (https://<dockarr subdomain>.<domain>)
// while Traefik serves it. Empty when there's neither.
func (s *Server) passkeyOrigin(ctx context.Context) string {
	if s.Config.URL != "" {
		return s.Config.URL
	}
	if s.Stack == nil {
		return ""
	}
	cfg, err := s.Stack.Config(ctx)
	if err != nil {
		return ""
	}
	domain, sub := cfg.Global["domain"], cfg.Global["dockarr_subdomain"]
	if t := cfg.Services["traefik"]; t == nil || !t.Enabled || domain == "" || sub == "" {
		return ""
	}
	return "https://" + sub + "." + domain
}

// passkeys is the passkey setup for passkeyOrigin, or nil when there's no
// address for them.
func (s *Server) passkeys(ctx context.Context) *auth.Passkeys {
	if s.Passkeys != nil {
		return s.Passkeys
	}
	origin := s.passkeyOrigin(ctx)
	d := &s.derived
	d.mu.Lock()
	defer d.mu.Unlock()
	if origin != d.origin {
		d.origin, d.passkeys = origin, nil
		if origin != "" {
			p, err := auth.NewPasskeys(origin)
			if err != nil {
				slog.Warn("passkeys for dockarr's name on the domain", "origin", origin, "err", err)
			}
			d.passkeys = p
		}
	}
	return d.passkeys
}
