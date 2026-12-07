package wiring

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/plex"
)

// Plex adds a tuner's new channels turned off. The self-heal job turns on
// the new channels on dockarr's tuners once their guide has them, so a
// channel made in Tunarr, or chosen in Dispatcharr, shows in Plex within a
// minute. A channel is new while Plex has no mapping for it: ones turned off
// in Plex stay off. It never adds a tuner; Register in Plex does that.

// missRetry is how long a tuner's new channels that the guide lacked wait
// before the guide is read again for them, unless they change.
const missRetry = time.Hour

// healChannels turns on new channels on the Live TV tuners Plex has.
func (r *run) healChannels(ctx context.Context, note func(app, msg string, ok bool)) {
	pms := r.plexServer()
	if pms == nil {
		return
	}
	var dvrs []plex.DVR
	for _, t := range tuners {
		if !r.enabled(t.id) || !r.running(ctx, t.id) || t.id == "tunarr" && r.tunarrEmpty(ctx) {
			continue
		}
		base, err := r.lanURL(t.id)
		if err != nil {
			continue
		}
		if dvrs == nil {
			if dvrs, err = pms.DVRs(ctx); err != nil {
				return
			}
		}
		dvr, _, ok := findDVR(dvrs, base+t.device)
		if !ok {
			continue
		}
		n, err := r.newChannels(ctx, pms, dvr, base+t.device)
		switch {
		case err != nil:
			note(t.title, "couldn't turn on its new channels in Plex: "+err.Error(), false)
		case n > 0:
			note(t.title, "turned on "+plural(n, "new channel")+" in Plex", true)
		}
	}
}

// newChannels turns on the tuner's channels that Plex has no mapping for
// and the guide has, keeping every other mapping as it is. Reading from Plex
// failing isn't reported: Plex is busy, and the next round tries again.
func (r *run) newChannels(ctx context.Context, pms *plex.PMS, dvr plex.DVR, uri string) (int, error) {
	// The list leaves out the channel mappings; the DVR itself has them.
	full, err := pms.DVR(ctx, dvr.Key)
	if err != nil {
		return 0, nil
	}
	_, dev, ok := findDVR([]plex.DVR{full}, uri)
	if !ok {
		return 0, nil
	}
	chans, err := pms.DeviceChannels(ctx, dev.Key)
	if err != nil {
		return 0, nil
	}
	to := map[string]plex.GuideChannel{}
	var on []string
	for _, m := range dev.Mappings {
		to[m.DeviceID] = plex.GuideChannel{Key: m.ChannelKey, Identifier: m.LineupID}
		if m.Enabled == "1" {
			on = append(on, m.DeviceID)
		}
	}
	var fresh []plex.DeviceChannel
	var ids []string
	for _, c := range chans {
		if _, mapped := to[c.Key]; !mapped {
			fresh = append(fresh, c)
			ids = append(ids, c.Key)
		}
	}
	missed := strings.Join(ids, ",")
	if len(fresh) == 0 || r.guideMisses.recent(uri, missed) {
		return 0, nil
	}
	guide, err := pms.GuideChannels(ctx, dvr.Lineup)
	if err != nil {
		return 0, nil
	}
	match := plex.MatchChannels(fresh, guide)
	if len(match) == 0 {
		r.guideMisses.set(uri, missed)
		return 0, nil
	}
	for k, g := range match {
		to[k] = g
		on = append(on, k)
	}
	if err := pms.MapChannels(ctx, dev.Key, to, on); err != nil {
		return 0, err
	}
	// The guide's listings for the new channels.
	return len(match), pms.ReloadGuide(ctx, dvr.Key)
}

// missCache remembers, per tuner, the new channels its guide didn't have,
// so the guide (which can be large) isn't read every minute for them.
type missCache struct {
	mu sync.Mutex
	m  map[string]miss
}

type miss struct {
	ids string
	at  time.Time
}

// recent reports whether these channels were missed within missRetry.
func (c *missCache) recent(uri, ids string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	m, ok := c.m[uri]
	return ok && m.ids == ids && time.Since(m.at) < missRetry
}

func (c *missCache) set(uri, ids string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]miss{}
	}
	c.m[uri] = miss{ids, time.Now()}
}
