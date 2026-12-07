package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/downloads"
	"github.com/empus/dockarr/internal/host"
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
	paused := s.guardPaused(ctx)
	switch {
	case used >= pause:
		items, _ := d.Unfinished(ctx) // a client that can't be read is retried next round
		n := 0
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
				note("Scratch disk", fmt.Sprintf("Over %d%% full, but pausing downloads failed: %v", pause, err), false)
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
			s.saveGuardPaused(ctx, paused)
			note("Scratch disk", fmt.Sprintf("Over %d%% full, so dockarr paused the downloads. They resume once it's below %d%%: let some finish moving to the share, or free up space.", pause, resume), false)
		}
	case used < resume && len(paused) > 0:
		for c, ids := range paused {
			if err := d.SetPaused(ctx, c, ids, false); err != nil && !errors.Is(err, wiring.ErrDisabled) {
				note("Scratch disk", "Couldn't resume the downloads dockarr paused: "+err.Error(), false)
				return
			}
		}
		s.saveGuardPaused(ctx, nil)
		note("Scratch disk", fmt.Sprintf("Below %d%% full again, so dockarr resumed the downloads it paused.", resume), true)
	}
}

// scratchUsed is how full the scratch disk is, in percent, as the download
// clients see it.
func (s *Service) scratchUsed(ctx context.Context) (int, bool) {
	for _, id := range []string{qbit, sab} {
		out, err := host.Exec(ctx, s.docker, nil, id, "df", "-Pk", "/scratch")
		if err != nil {
			continue // not running, or not deployed
		}
		ls := strings.Split(strings.TrimSpace(out), "\n")
		if total, free, ok := parseDF(ls[len(ls)-1]); ok && total > 0 {
			return int(100 - free*100/total), true
		}
	}
	return 0, false
}

// guardPaused returns what the guard paused, by client.
func (s *Service) guardPaused(ctx context.Context) map[string][]string {
	out := map[string][]string{}
	rows, err := s.store.Settings(ctx)
	if err != nil {
		return out
	}
	for _, r := range rows {
		if r.Key == guardKey {
			_ = json.Unmarshal([]byte(r.Value), &out)
		}
	}
	return out
}

func (s *Service) saveGuardPaused(ctx context.Context, paused map[string][]string) {
	if len(paused) == 0 {
		_ = s.store.SaveSettings(ctx, nil, []string{guardKey})
		return
	}
	raw, _ := json.Marshal(paused)
	_ = s.store.SaveSettings(ctx, []store.Setting{{Key: guardKey, Value: string(raw)}}, nil)
}
