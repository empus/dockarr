package downloads

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/empus/dockarr/internal/wiring"
)

// importBlocked is the app's tracked state for a finished download it won't
// import by itself, e.g. a release it matched only by ID (its name didn't
// match the title), which Sonarr and Radarr leave for you to confirm.
const importBlocked = "importBlocked"

// ErrNotBlocked means the app isn't holding the download for an import.
var ErrNotBlocked = errors.New("that download isn't waiting for a manual import")

// Stuck is a finished download Sonarr or Radarr holds for a manual import.
type Stuck struct {
	App      string
	ID       string // the client's ID: the torrent hash or SABnzbd's job ID
	Title    string // what the app matched it to, with episodes
	Release  string
	Messages []string
}

// Stuck lists the downloads Sonarr and Radarr hold for a manual import.
func (h *Hub) Stuck(ctx context.Context) ([]Stuck, error) {
	var out []Stuck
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
		for id, t := range q {
			if t.media.State == importBlocked {
				title := t.media.Title
				if t.media.Detail != "" {
					title += " " + t.media.Detail
				}
				out = append(out, Stuck{App: app, ID: id, Title: title, Release: t.item.Name, Messages: t.media.Messages})
			}
		}
	}
	return out, errors.Join(errs...)
}

// ImportResult says what a manual import started.
type ImportResult struct {
	Imported int      `json:"imported" doc:"Files the app is importing"`
	Skipped  []string `json:"skipped" doc:"Files left out, each with why"`
}

// candidate is a file the app's manual import offers from a download.
type candidate struct {
	Path         string             `json:"path"`
	RelativePath string             `json:"relativePath"`
	Series       *struct{ ID int }  `json:"series"`
	Episodes     []struct{ ID int } `json:"episodes"`
	Movie        *struct{ ID int }  `json:"movie"`
	Quality      json.RawMessage    `json:"quality"`
	Languages    json.RawMessage    `json:"languages"`
	ReleaseGroup string             `json:"releaseGroup"`
	IndexerFlags int                `json:"indexerFlags"`
	ReleaseType  string             `json:"releaseType"`
	Rejections   []struct {
		Reason string `json:"reason"`
	} `json:"rejections"`
}

// Import imports a download the app holds for a manual import into the
// title the app matched it to, as the app's own Manual Import does. Files
// the app rejects, or can't place, are skipped with the reason.
func (h *Hub) Import(ctx context.Context, id string) (ImportResult, error) {
	a, t, err := h.blocked(ctx, id)
	if err != nil {
		return ImportResult{}, err
	}
	var files []candidate
	q := url.Values{"downloadId": {t.downloadID}, "filterExistingFiles": {"true"}}
	if err := a.get(ctx, "/manualimport?"+q.Encode(), &files); err != nil {
		return ImportResult{}, err
	}
	res := ImportResult{Skipped: []string{}}
	var send []map[string]any
	for _, f := range files {
		name := cmp.Or(f.RelativePath, path.Base(f.Path))
		file := map[string]any{"path": f.Path, "quality": f.Quality, "languages": f.Languages,
			"releaseGroup": f.ReleaseGroup, "downloadId": t.downloadID, "indexerFlags": f.IndexerFlags}
		var why string
		switch {
		case len(f.Rejections) > 0:
			reasons := make([]string, len(f.Rejections))
			for i, r := range f.Rejections {
				reasons[i] = r.Reason
			}
			why = strings.Join(reasons, "; ")
		case a.app == Radarr && (f.Movie == nil || f.Movie.ID != t.media.ItemID):
			why = "Radarr didn't match it to " + t.media.Title
		case a.app == Sonarr && (f.Series == nil || f.Series.ID != t.media.ItemID || len(f.Episodes) == 0):
			why = "Sonarr couldn't tell which episodes of " + t.media.Title + " it is"
		}
		if why != "" {
			res.Skipped = append(res.Skipped, name+": "+why)
			continue
		}
		if a.app == Radarr {
			file["movieId"] = f.Movie.ID
		} else {
			ids := make([]int, len(f.Episodes))
			for i, e := range f.Episodes {
				ids[i] = e.ID
			}
			file["seriesId"], file["episodeIds"], file["releaseType"] = f.Series.ID, ids, f.ReleaseType
		}
		send = append(send, file)
	}
	if len(send) == 0 {
		return res, fmt.Errorf("%s has nothing it can import from it: %s", appName(a.app), strings.Join(res.Skipped, "; "))
	}
	defer h.Poke()
	cmd := map[string]any{"name": "ManualImport", "importMode": "auto", "files": send}
	if err := a.send(ctx, http.MethodPost, "/command", cmd); err != nil {
		return ImportResult{}, err
	}
	res.Imported = len(send)
	return res, nil
}

// Reject takes a download the app holds for a manual import out of its
// queue, blocklists the release and has the app search for another. The
// finished files stay in the client, untouched.
func (h *Hub) Reject(ctx context.Context, id string) error {
	a, t, err := h.blocked(ctx, id)
	if err != nil {
		return err
	}
	defer h.Poke()
	q := url.Values{"removeFromClient": {"false"}, "blocklist": {"true"}, "skipRedownload": {"false"}}
	return a.send(ctx, http.MethodDelete, "/queue/bulk?"+q.Encode(), map[string]any{"ids": t.queueIDs})
}

// blocked finds the app holding download id for a manual import.
func (h *Hub) blocked(ctx context.Context, id string) (arr, *tracked, error) {
	for _, app := range []string{Sonarr, Radarr} {
		a, err := h.arr(ctx, app)
		if errors.Is(err, wiring.ErrDisabled) {
			continue
		} else if err != nil {
			return arr{}, nil, err
		}
		q, err := a.queue(ctx)
		if err != nil {
			return arr{}, nil, err
		}
		if t := q[strings.ToLower(id)]; t != nil {
			if t.media.State != importBlocked {
				return arr{}, nil, ErrNotBlocked
			}
			return a, t, nil
		}
	}
	return arr{}, nil, ErrNotFound
}
