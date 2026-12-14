package downloads

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/empus/dockarr/internal/wiring"
)

// Imported is a finished download Sonarr or Radarr kept trying to import
// although it already had: dockarr stopped it.
type Imported struct {
	App     string
	ID      string // the download's ID, lowercase
	Client  string // Qbit or Sab
	Title   string // what it was for, with episodes
	Release string
}

// gone is how Sonarr and Radarr say a download has nothing to import: on
// the queue entry, "No files found are eligible for import in <folder>"
// (the log says why: "Import failed, path does not exist…").
var gone = []string{"no files found are eligible for import", "path does not exist"}

// ClearImported stops Sonarr and Radarr retrying imports that already
// happened. When an app moves a finished Usenet download into the library
// but doesn't record it (it restarted part way, say), it keeps looking for
// the folder it emptied and logs an error every minute. A queue entry is
// cleared only when its download finished, the app finds nothing to import
// from its folder, and every episode (or the film) it was for has a file.
// Only the app's queue entry is removed: nothing is blocklisted or searched
// for, and the download client and its files are left alone.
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
		for key, t := range q {
			if !t.inLibrary || !t.media.Clearable {
				continue
			}
			if err := a.dismiss(ctx, t.queueIDs); err != nil {
				errs = append(errs, err)
				continue
			}
			title := t.media.Title
			if t.media.Detail != "" {
				title += " " + t.media.Detail
			}
			out = append(out, Imported{App: app, ID: key, Client: t.item.Client, Title: title, Release: t.item.Name})
		}
	}
	return out, errors.Join(errs...)
}

// ErrNotQueued means neither Sonarr nor Radarr has the download queued.
var ErrNotQueued = errors.New("that download isn't in Sonarr's or Radarr's queue any more")

// ErrNotClearable means the download isn't one the app has finished with.
var ErrNotClearable = errors.New("only a finished download the app finds nothing to import from can be cleared")

// Clear takes a finished download the app finds nothing to import from off
// Sonarr's or Radarr's queue, e.g. a season pack it imported that had fewer
// episodes than the season. Nothing is deleted, blocklisted or searched for.
func (h *Hub) Clear(ctx context.Context, id string) error {
	for _, app := range []string{Sonarr, Radarr} {
		a, err := h.arr(ctx, app)
		if errors.Is(err, wiring.ErrDisabled) {
			continue
		}
		if err != nil {
			return err
		}
		q, err := a.queue(ctx)
		if err != nil {
			return err
		}
		if t := q[strings.ToLower(id)]; t != nil {
			if !t.media.Clearable {
				return ErrNotClearable
			}
			defer h.Poke()
			return a.dismiss(ctx, t.queueIDs)
		}
	}
	return ErrNotQueued
}

// clearable says the download finished and the app finds nothing to import
// from it.
func (t *tracked) clearable() bool {
	return strings.EqualFold(t.item.Status, "completed") && mentions(t.media.Messages, gone...)
}

// dismiss takes entries off the app's queue only.
func (a arr) dismiss(ctx context.Context, ids []int) error {
	q := url.Values{"removeFromClient": {"false"}, "blocklist": {"false"}, "skipRedownload": {"true"}}
	return a.send(ctx, http.MethodDelete, "/queue/bulk?"+q.Encode(), map[string]any{"ids": ids})
}

// importedFrom counts the episodes Sonarr imported from a download.
func (a arr) importedFrom(ctx context.Context, downloadID string) (int, error) {
	q := url.Values{"downloadId": {downloadID}, "eventType": {"3"}, "page": {"1"}, "pageSize": {"1000"}} // downloadFolderImported
	var res struct {
		Records []struct {
			EpisodeID int `json:"episodeId"`
		} `json:"records"`
	}
	if err := a.get(ctx, "/history?"+q.Encode(), &res); err != nil {
		return 0, err
	}
	eps := map[int]bool{}
	for _, r := range res.Records {
		eps[r.EpisodeID] = true
	}
	return len(eps), nil
}

// explainPartial says, on a finished season pack Sonarr imported only part
// of and finds nothing more to import from, how much it imported and what
// to do. Counts are kept by
// download ID: they don't change once the download is finished.
func (h *Hub) explainPartial(ctx context.Context, a arr, q map[string]*tracked) {
	for key, t := range q {
		if a.app != Sonarr || !t.media.Clearable || t.inLibrary {
			continue
		}
		h.mu.Lock()
		n, ok := h.imported[key]
		h.mu.Unlock()
		if !ok {
			var err error
			if n, err = a.importedFrom(ctx, t.downloadID); err != nil {
				continue // said next time
			}
			h.mu.Lock()
			h.imported[key] = n
			h.mu.Unlock()
		}
		if n > 0 {
			t.media.Messages = append([]string{fmt.Sprintf("Sonarr imported %d of its %d episodes, and the rest aren't in the "+
				"download. Clear it from Sonarr's queue (the files stay), and unmonitor the missing episodes in Sonarr unless "+
				"you want it to search for them.", n, len(t.episodes))}, t.media.Messages...)
		}
	}
}

// mentions reports whether a message contains any of these lowercase
// phrases.
func mentions(messages []string, phrases ...string) bool {
	for _, m := range messages {
		for _, p := range phrases {
			if strings.Contains(strings.ToLower(m), p) {
				return true
			}
		}
	}
	return false
}
