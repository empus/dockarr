package wiring

import (
	"context"
	"errors"

	"github.com/empus/dockarr/internal/plex"
	"github.com/empus/dockarr/internal/stack"
)

// ErrDisabled is returned for an app that isn't turned on.
var ErrDisabled = errors.New("not turned on")

// Endpoint returns where dockarr reaches an enabled app's web port, and the
// API key dockarr generated for it (empty if it has none). The key is for
// server-side calls only: it's never sent to the browser.
func (w *Wirer) Endpoint(ctx context.Context, id string) (base, key string, err error) {
	a, err := w.Access(ctx, id)
	return a.Base, a.Key, err
}

// Access is how dockarr reaches an enabled app and signs in to it. Its
// secrets are for server-side calls only.
type Access struct {
	Base string // e.g. http://sonarr:8989
	Key  string // the API key, if the app has one
	// User and Password are the shared app login, for qBittorrent.
	User, Password string
	// VPN reports whether the app's traffic goes through the VPN.
	VPN bool
}

// Access returns how to reach an enabled app: its base URL, its API key
// (SABnzbd's is read from its own config) and the app login for qBittorrent.
func (w *Wirer) Access(ctx context.Context, id string) (Access, error) {
	r, err := w.start(ctx, nil)
	if err != nil {
		return Access{}, err
	}
	if !r.enabled(id) {
		return Access{}, ErrDisabled
	}
	base, err := r.locate(id)
	if err != nil {
		return Access{}, err
	}
	a := Access{Base: base, Key: r.cfg.Services[id].Values["api_key"]}
	if mf, ok := r.Stack.Catalog().Get(id); ok {
		a.VPN = stack.Routed(mf, r.cfg)
	}
	switch id {
	case sabnzbd:
		a.Key, err = r.sabKey()
	case "qbittorrent":
		a.User, a.Password = r.cfg.Global["app_username"], r.cfg.Global["app_password"]
	}
	return a, err
}

// Plex returns the Plex server picked in Settings → Plex, with its token,
// or ErrDisabled before one is. The token is for server-side calls only.
func (w *Wirer) Plex(ctx context.Context) (*plex.PMS, error) {
	r, err := w.start(ctx, nil)
	if err != nil {
		return nil, err
	}
	if p := r.plexServer(); p != nil {
		return p, nil
	}
	return nil, ErrDisabled
}
