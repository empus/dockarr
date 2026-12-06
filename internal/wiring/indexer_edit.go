package wiring

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Editing and removing indexers in Prowlarr. Secrets are never sent to the
// browser: the form shows them as saved, and an empty one keeps its value.

// indexer reads one indexer from Prowlarr.
func indexer(ctx context.Context, a api, id int) (provider, error) {
	var p provider
	err := a.get(ctx, fmt.Sprintf("/indexer/%d", id), &p)
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusNotFound {
		return nil, &Rejected{"Prowlarr has no indexer with ID " + fmt.Sprint(id)}
	}
	return p, err
}

// IndexerSettings returns an indexer's form with its current values, for
// editing. Secrets come back empty, marked as saved.
func (w *Wirer) IndexerSettings(ctx context.Context, id int) (IndexerForm, error) {
	_, a, err := w.prowlarr(ctx)
	if err != nil {
		return IndexerForm{}, err
	}
	p, err := indexer(ctx, a, id)
	if err != nil {
		return IndexerForm{}, err
	}
	f := form(p)
	f.Name = str(p["name"])
	for i, fd := range f.Fields {
		if fd.Type == "secret" {
			f.Fields[i].Saved = str(fd.Value) != ""
			f.Fields[i].Value = ""
		}
	}
	return f, nil
}

// UpdateIndexer changes an indexer's fields. Prowlarr tests it before
// saving; then it's synced to Sonarr and Radarr.
func (w *Wirer) UpdateIndexer(ctx context.Context, id int, values map[string]any) (Indexer, error) {
	r, a, err := w.prowlarr(ctx)
	if err != nil {
		return Indexer{}, err
	}
	p, err := indexer(ctx, a, id)
	if err != nil {
		return Indexer{}, err
	}
	if err := apply(p, values, true); err != nil {
		return Indexer{}, err
	}
	start := time.Now()
	err = a.do(ctx, http.MethodPut, fmt.Sprintf("/indexer/%d", id), jsonBody(p), "application/json", nil)
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusBadRequest {
		return Indexer{}, &Rejected{"Prowlarr couldn't save it: " + siteError(se.body) + siteAnswer(ctx, a, start)}
	}
	if err != nil {
		return Indexer{}, err
	}
	ix := Indexer{ID: id, Name: str(p["name"]), Protocol: protocol(p), Enabled: p["enable"] == true, Priority: priority(p)}
	return ix, r.syncIndexers(ctx, a)
}

// RemoveIndexer deletes an indexer from Prowlarr, which then removes it from
// Sonarr and Radarr when it syncs.
func (w *Wirer) RemoveIndexer(ctx context.Context, id int) error {
	r, a, err := w.prowlarr(ctx)
	if err != nil {
		return err
	}
	if _, err := indexer(ctx, a, id); err != nil {
		return err
	}
	if err := a.do(ctx, http.MethodDelete, fmt.Sprintf("/indexer/%d", id), nil, "", nil); err != nil {
		return err
	}
	return r.syncIndexers(ctx, a)
}
