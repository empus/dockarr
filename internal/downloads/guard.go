package downloads

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/wiring"
)

// Unfinished returns the downloads that are downloading, stalled or waiting
// in the queue, in the clients that are on: what fills the scratch disk.
// Paused, finished, seeding and post-processing ones aren't included.
func (h *Hub) Unfinished(ctx context.Context) ([]Download, error) {
	var out []Download
	var errs []error
	for _, c := range []string{Qbit, Sab} {
		a, err := h.locate(ctx, c)
		if errors.Is(err, wiring.ErrDisabled) {
			continue
		}
		var items []Download
		if err == nil {
			items, err = h.items(ctx, c, a)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, it := range items {
			if slices.Contains([]string{Downloading, Stalled, Queued}, it.State) {
				out = append(out, it)
			}
		}
	}
	return out, errors.Join(errs...)
}

// SetPaused pauses or resumes some of a client's downloads. IDs it no
// longer has are ignored.
func (h *Hub) SetPaused(ctx context.Context, client string, ids []string, pause bool) error {
	if len(ids) == 0 {
		return nil
	}
	a, err := h.locate(ctx, client)
	if err != nil {
		return err
	}
	defer h.Poke()
	if client == Qbit {
		return h.qbit.pause(ctx, a, strings.Join(ids, "|"), pause)
	}
	var errs []error
	for _, id := range ids {
		errs = append(errs, h.sab.pause(ctx, a, id, pause))
	}
	return errors.Join(errs...)
}
