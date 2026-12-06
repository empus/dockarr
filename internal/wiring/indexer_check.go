package wiring

import (
	"context"
	"fmt"
	"strings"
)

// CheckIndexers reports Prowlarr's indexers, whether Prowlarr has seen them
// failing, and whether Sonarr and Radarr received them.
func (w *Wirer) CheckIndexers(ctx context.Context) []Finding {
	ix := Finding{ID: "indexers", Label: "Indexers in Prowlarr", Status: Fail}
	r, a, err := w.prowlarr(ctx)
	if err != nil {
		ix.Detail = err.Error()
		return []Finding{ix}
	}
	list, err := r.indexers(ctx, a)
	if err != nil {
		ix.Detail = err.Error()
		return []Finding{ix}
	}
	// Prowlarr's own failure tracking, not a fresh test: testing signs in to
	// every tracker, and private trackers don't like needless requests.
	var c checker
	var names []string
	client := map[string]string{"torrent": "qbittorrent", "usenet": "sabnzbd"}
	for _, i := range list {
		switch {
		case !i.Enabled:
			c.caution("%s is turned off", i.Name)
		case !r.enabled(client[i.Protocol]):
			c.caution("%s is a %s indexer, but %s is off, so Sonarr and Radarr can't download what it finds", i.Name, i.Protocol, r.name(client[i.Protocol]))
		case i.Problem != "":
			c.fail("%s is %s. Test it to see why.", i.Name, i.Problem)
		default:
			names = append(names, i.Name)
		}
	}
	if len(list) == 0 {
		c.fail("none yet. Add one below.")
	} else if len(names) > 0 {
		c.good(strings.Join(names, ", ") + " working")
	}
	ix.Status, ix.Detail = c.result()
	out := []Finding{ix}
	for _, id := range []string{"sonarr", "radarr"} {
		if !r.enabled(id) || len(names) == 0 {
			continue
		}
		f := Finding{ID: "sync-" + id, Label: r.name(id) + " has them"}
		app, err := r.client(id)
		var got []provider
		if err == nil {
			err = app.get(ctx, "/indexer", &got)
		}
		switch {
		case err != nil:
			f.Status, f.Detail = Fail, err.Error()
		case len(got) == 0:
			f.Status, f.Detail = Warn, "not yet. Prowlarr syncs only indexers with "+map[string]string{"sonarr": "TV", "radarr": "movie"}[id]+" categories; Sync now pushes them."
		default:
			f.Status, f.Detail = OK, fmt.Sprintf("%d from Prowlarr", len(got))
		}
		out = append(out, f)
	}
	return out
}
