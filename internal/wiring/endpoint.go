package wiring

import (
	"context"
	"errors"
)

// ErrDisabled is returned for an app that isn't turned on.
var ErrDisabled = errors.New("not turned on")

// Endpoint returns where dockarr reaches an enabled app's web port, and the
// API key dockarr generated for it (empty if it has none). The key is for
// server-side calls only: it's never sent to the browser.
func (w *Wirer) Endpoint(ctx context.Context, id string) (base, key string, err error) {
	r, err := w.start(ctx, nil)
	if err != nil {
		return "", "", err
	}
	if !r.enabled(id) {
		return "", "", ErrDisabled
	}
	base, err = r.locate(id)
	return base, r.cfg.Services[id].Values["api_key"], err
}
