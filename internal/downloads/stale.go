package downloads

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/empus/dockarr/internal/wiring"
)

// Imported is a finished download Sonarr or Radarr kept trying to import
// although it already had: dockarr stopped it.
type Imported struct {
	App     string
	Title   string // what it was for, with episodes
	Release string
}

// gone is how Sonarr and Radarr say a download's folder isn't there.
const gone = "path does not exist"

// ClearImported stops Sonarr and Radarr retrying imports that already
// happened. When an app moves a finished Usenet download into the library
// but doesn't record it (it restarted part way, say), it keeps looking for
// the folder it emptied and logs an error every minute. A queue entry is
// cleared only when its download finished, the app says its folder is
// gone, and every episode (or the film) it was for has a file. Only the
// app's queue entry is removed: nothing is blocklisted or searched for, and
// the download client and its files are left alone.
func (h *Hub) ClearImported(ctx context.Context) ([]Imported, error) {
	var out []Imported
	var errs []error
	for _, app := range []string{Sonarr, Radarr} {
		a, err := h.arr(ctx, app)
		if errors.Is(err, wiring.ErrDisabled) {
			continue
		}
		var q map[string]*tracked
		if err == nil {
			q, err = a.queue(ctx)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, t := range q {
			if !t.inLibrary || !strings.EqualFold(t.item.Status, "completed") || !mentions(t.media.Messages, gone) {
				continue
			}
			qp := url.Values{"removeFromClient": {"false"}, "blocklist": {"false"}, "skipRedownload": {"true"}}
			if err := a.send(ctx, http.MethodDelete, "/queue/bulk?"+qp.Encode(), map[string]any{"ids": t.queueIDs}); err != nil {
				errs = append(errs, err)
				continue
			}
			title := t.media.Title
			if t.media.Detail != "" {
				title += " " + t.media.Detail
			}
			out = append(out, Imported{App: app, Title: title, Release: t.item.Name})
		}
	}
	return out, errors.Join(errs...)
}

func mentions(messages []string, s string) bool {
	for _, m := range messages {
		if strings.Contains(strings.ToLower(m), s) {
			return true
		}
	}
	return false
}
