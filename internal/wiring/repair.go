package wiring

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

// Repairs each put one thing right in one app, and nothing else, for a
// failed check's Fix. Each answers a problem its check words as old → new.
const (
	RepairQbitCategory = "qbit-category" // the qBittorrent client's category in Sonarr or Radarr
	RepairSabCategory  = "sab-category"  // the SABnzbd client's category in Sonarr or Radarr
	RepairRecycleBin   = "recycle-bin"   // Sonarr's or Radarr's recycle bin folder
)

// Problem is one thing wrong with an app, as its check found it.
type Problem struct {
	Text   string `json:"text"`
	Repair string `json:"repair,omitempty" doc:"The repair that puts just this right, if there is one"`
}

// Repair puts just the named problems right in one app, then checks that
// app again and fails if any of them is still there.
func (w *Wirer) Repair(ctx context.Context, out io.Writer, folders Folders, app string, repairs []string) error {
	for _, k := range repairs { // all or nothing: no change before an unknown one
		if !slices.Contains([]string{RepairQbitCategory, RepairSabCategory, RepairRecycleBin}, k) {
			return fmt.Errorf("unknown repair %q", k)
		}
	}
	r, err := w.start(ctx, folders)
	if err != nil {
		return err
	}
	cfg, ok := arrs[app]
	switch {
	case !ok:
		return fmt.Errorf("%s has no repairs", app)
	case !r.enabled(app) || !r.running(ctx, app):
		return fmt.Errorf("%s isn't running", r.name(app))
	}
	a, err := r.client(app)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "› %s\n", r.name(app))
	var errs []error
	for _, k := range repairs {
		switch k {
		case RepairQbitCategory:
			errs = append(errs, setField(ctx, out, a, "/downloadclient", "QBittorrent", "qBittorrent category", cfg.field, r.cfg.Global[cfg.category]))
		case RepairSabCategory:
			errs = append(errs, setField(ctx, out, a, "/downloadclient", "Sabnzbd", "SABnzbd category", cfg.field, r.cfg.Global[cfg.category]))
		case RepairRecycleBin:
			errs = append(errs, r.setRecycleBin(ctx, out, a))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	var c checker
	r.checkArr(ctx, &c, app)
	var still []string
	for _, p := range c.bad {
		if p.Repair != "" && slices.Contains(repairs, p.Repair) {
			still = append(still, p.Text)
		}
	}
	if len(still) > 0 {
		return fmt.Errorf("%s still has: %s", r.name(app), strings.Join(still, "; "))
	}
	return nil
}

// setField changes one field of the app's existing provider of an
// implementation, leaving the rest as they are.
func setField(ctx context.Context, out io.Writer, a api, path, impl, what, field string, value any) error {
	var list []provider
	if err := a.get(ctx, path, &list); err != nil {
		return err
	}
	p := find(list, impl)
	if p == nil {
		return fmt.Errorf("%s: it isn't connected, so there's nothing to change; Deploy and connect in Settings → Apps adds it", what)
	}
	fmt.Fprintf(out, "  %s %v → %v\n", what, p.field(field), value)
	p.set(field, value)
	if err := a.send(ctx, http.MethodPut, fmt.Sprintf("%s/%v?forceSave=true", path, p["id"]), p); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// setRecycleBin changes only the app's recycle bin folder.
func (r *run) setRecycleBin(ctx context.Context, out io.Writer, a api) error {
	var mm map[string]any
	if err := a.get(ctx, "/config/mediamanagement", &mm); err != nil {
		return err
	}
	bin := r.share(ctx, "recycle_dir")
	fmt.Fprintf(out, "  recycle bin %v → %s\n", mm["recycleBin"], bin)
	mm["recycleBin"] = bin
	if err := a.send(ctx, http.MethodPut, fmt.Sprintf("/config/mediamanagement/%v", mm["id"]), mm); err != nil {
		return fmt.Errorf("recycle bin (is %s on the share?): %w", bin, err)
	}
	return nil
}
