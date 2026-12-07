package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/empus/dockarr/internal/downloads"
	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/wiring"
)

// guardKey holds the downloads the scratch guard paused, as
// {"qbittorrent": [hashes], "sabnzbd": [job IDs]}, so it resumes only those,
// even after a restart.
const guardKey = "guard.paused"

// Downloads pauses and resumes downloads for the scratch guard.
type Downloads interface {
	Unfinished(ctx context.Context) ([]downloads.Download, error)
	SetPaused(ctx context.Context, client string, ids []string, pause bool) error
}

// Guard keeps the scratch disk from filling: at or above the pause level it
// pauses every unfinished download (new ones too, as they arrive), and once
// the disk is below the resume level it resumes the ones it paused.
// Downloads you paused stay paused. Seeding happens on the share, so
// seeding torrents are left alone. It never deletes anything.
func (s *Service) Guard(ctx context.Context, d Downloads, note Note) {
	e, err := s.env(ctx)
	if err != nil {
		return
	}
	pause, resume := e.globalInt("scratch_pause_pct"), e.globalInt("scratch_resume_pct")
	if resume >= pause || pause > 98 || resume < 10 {
		return // the Scratch disk step shows why
	}
	used, ok := s.scratchUsed(ctx)
	if !ok {
		return
	}
	switch {
	case used >= pause:
		n, err := s.pauseDownloads(ctx, d, guardKey)
		if err != nil {
			note("Scratch disk", fmt.Sprintf("Over %d%% full, but pausing downloads failed: %v", pause, err), false)
		}
		if n > 0 {
			note("Scratch disk", fmt.Sprintf("Over %d%% full, so dockarr paused the downloads. They resume once it's below %d%%: let some finish moving to the share, or free up space.", pause, resume), false)
		}
	case used < resume && len(s.pausedBy(ctx, guardKey)) > 0:
		if err := s.resumeDownloads(ctx, d, guardKey, shareGuardKey); err != nil {
			note("Scratch disk", "Couldn't resume the downloads dockarr paused: "+err.Error(), false)
			return
		}
		note("Scratch disk", fmt.Sprintf("Below %d%% full again, so dockarr resumed the downloads it paused.", resume), true)
	}
}

// pauseDownloads pauses every unfinished download not paused yet and adds
// them to what key records, returning how many it paused. A client that
// can't be read is tried again next round.
func (s *Service) pauseDownloads(ctx context.Context, d Downloads, key string) (int, error) {
	items, _ := d.Unfinished(ctx)
	paused := s.pausedBy(ctx, key)
	n := 0
	var failed error
	for _, c := range []string{downloads.Qbit, downloads.Sab} {
		var ids []string
		for _, it := range items {
			if it.Client == c {
				ids = append(ids, it.ID)
			}
		}
		if len(ids) == 0 {
			continue
		}
		if err := d.SetPaused(ctx, c, ids, true); err != nil {
			failed = err
			continue
		}
		for _, id := range ids {
			if !slices.Contains(paused[c], id) {
				paused[c] = append(paused[c], id)
			}
		}
		n += len(ids)
	}
	if n > 0 {
		s.savePaused(ctx, key, paused)
	}
	return n, failed
}

// resumeDownloads resumes what key records, except downloads the other
// guard still holds paused, and forgets them.
func (s *Service) resumeDownloads(ctx context.Context, d Downloads, key, other string) error {
	held := s.pausedBy(ctx, other)
	for c, ids := range s.pausedBy(ctx, key) {
		ids = slices.DeleteFunc(ids, func(id string) bool { return slices.Contains(held[c], id) })
		if len(ids) == 0 {
			continue
		}
		if err := d.SetPaused(ctx, c, ids, false); err != nil && !errors.Is(err, wiring.ErrDisabled) {
			return err
		}
	}
	s.savePaused(ctx, key, nil)
	return nil
}

// scratchUsed is how full the scratch disk is, in percent, as the download
// clients see it.
func (s *Service) scratchUsed(ctx context.Context) (int, bool) {
	d, ok := s.dfIn(ctx, []string{qbit, sab}, "/scratch")
	if !ok {
		return 0, false
	}
	return int(100 - d.Free*100/d.Total), true
}

// pausedBy returns what a guard paused, by client.
func (s *Service) pausedBy(ctx context.Context, key string) map[string][]string {
	out := map[string][]string{}
	rows, err := s.store.Settings(ctx)
	if err != nil {
		return out
	}
	for _, r := range rows {
		if r.Key == key {
			_ = json.Unmarshal([]byte(r.Value), &out)
		}
	}
	return out
}

func (s *Service) savePaused(ctx context.Context, key string, paused map[string][]string) {
	if len(paused) == 0 {
		_ = s.store.SaveSettings(ctx, nil, []string{key})
		return
	}
	raw, _ := json.Marshal(paused)
	_ = s.store.SaveSettings(ctx, []store.Setting{{Key: key, Value: string(raw)}}, nil)
}
