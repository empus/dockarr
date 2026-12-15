package downloads

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/wiring"
)

// ErrNotFound means the download isn't in its client any more.
var ErrNotFound = errors.New("that download isn't in its client any more")

// ErrFinished means the download has finished, so its files are kept:
// dockarr only removes downloads still in progress, or failed ones.
var ErrFinished = errors.New("that download has finished, so dockarr leaves its files alone; manage it in the client")

// find reads a download from its client now.
func (h *Hub) find(ctx context.Context, client, id string) (Download, error) {
	a, err := h.locate(ctx, client)
	if err != nil {
		return Download{}, err
	}
	items, err := h.items(ctx, client, a)
	if err != nil {
		return Download{}, err
	}
	i := slices.IndexFunc(items, func(it Download) bool { return strings.EqualFold(it.ID, id) })
	if i < 0 {
		return Download{}, ErrNotFound
	}
	return items[i], nil
}

// items reads a client's downloads now.
func (h *Hub) items(ctx context.Context, client string, a wiring.Access) ([]Download, error) {
	switch client {
	case Qbit:
		return h.qbit.torrents(ctx, a)
	case Sab:
		_, items, err := h.sab.items(ctx, a)
		return items, err
	}
	return nil, fmt.Errorf("unknown client %q", client)
}

// Pause pauses or resumes a download in its client.
func (h *Hub) Pause(ctx context.Context, client, id string, pause bool) error {
	it, err := h.find(ctx, client, id)
	if err != nil {
		return err
	}
	a, err := h.locate(ctx, client)
	if err != nil {
		return err
	}
	if client == Qbit {
		err = h.qbit.pause(ctx, a, it.ID, pause)
	} else {
		err = h.sab.pause(ctx, a, it.ID, pause)
	}
	h.Poke()
	return err
}

// Remove deletes a download that's still in progress or has failed, and
// what it has downloaded so far. One Sonarr or Radarr sent is removed through that app,
// so it knows; with blocklist, the app won't grab that release again and
// searches for another. A finished download is never removed, unless it
// failed: its files aren't usable.
func (h *Hub) Remove(ctx context.Context, client, id string, blocklist bool) error {
	it, err := h.find(ctx, client, id)
	if err != nil {
		return err
	}
	if it.State != Failed && (it.Progress >= 1 || slices.Contains([]string{Seeding, Done, Processing}, it.State)) {
		return ErrFinished
	}
	defer h.Poke()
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
		if t := q[strings.ToLower(it.ID)]; t != nil {
			return a.remove(ctx, t.queueIDs, blocklist)
		}
	}
	a, err := h.locate(ctx, client)
	if err != nil {
		return err
	}
	if client == Qbit {
		// Files qBittorrent lost were moved or deleted outside it: whatever
		// is left at its path now isn't its to delete.
		return h.qbit.remove(ctx, a, it.ID, it.Status != "missingFiles")
	}
	return h.sab.remove(ctx, a, it.ID, it.State == Failed)
}

// ErrNotTorrent means only a torrent's files can be checked again.
var ErrNotTorrent = errors.New("only a torrent's files can be checked again")

// Recheck has qBittorrent check a torrent's files on disk again, e.g. after
// its missing files were put back; it then seeds or downloads what's left.
func (h *Hub) Recheck(ctx context.Context, client, id string) error {
	if client != Qbit {
		return ErrNotTorrent
	}
	it, err := h.find(ctx, client, id)
	if err != nil {
		return err
	}
	a, err := h.locate(ctx, client)
	if err != nil {
		return err
	}
	defer h.Poke()
	return h.qbit.recheck(ctx, a, it.ID)
}

// Search asks Sonarr or Radarr to search for these episodes or films, or
// with none, for everything missing (kind "missing") or below its quality
// target ("cutoff").
func (h *Hub) Search(ctx context.Context, app, kind string, ids []int) error {
	a, err := h.arr(ctx, app)
	if err != nil {
		return err
	}
	return a.search(ctx, kind, ids)
}

// Wanted returns a page of what an app still wants.
func (h *Hub) Wanted(ctx context.Context, app, kind string, page, size int) (WantedPage, error) {
	a, err := h.arr(ctx, app)
	if err != nil {
		return WantedPage{}, err
	}
	return a.wanted(ctx, kind, page, size)
}

// Recent returns the latest imports and failures from Sonarr and Radarr,
// newest first. An app that's off is left out.
func (h *Hub) Recent(ctx context.Context, n int) ([]Finished, error) {
	out := []Finished{}
	for _, app := range []string{Sonarr, Radarr} {
		a, err := h.arr(ctx, app)
		if errors.Is(err, wiring.ErrDisabled) {
			continue
		}
		if err != nil {
			return nil, err
		}
		ev, err := a.recent(ctx, n)
		if err != nil {
			return nil, err
		}
		out = append(out, ev...)
	}
	slices.SortStableFunc(out, func(a, b Finished) int { return strings.Compare(b.Date, a.Date) })
	return out[:min(n, len(out))], nil
}
