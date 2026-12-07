// Package heal is dockarr's self-heal job. Every minute it repairs what
// commonly breaks a running stack after a VPN blip or a restart, and only
// what it can confirm: it keeps the VPN on its pinned server, keeps
// qBittorrent on gluetun's network and the VPN's port, asks trackers again
// for stalled torrents, clears the backoff Sonarr, Radarr and Prowlarr put
// on download clients and indexers once their dependency works again, and
// turns on new Live TV channels in Plex.
//
// It's a repair layer, not something the stack depends on: while dockarr is
// stopped the stack keeps running, it just isn't repaired.
package heal

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/wiring"
)

const (
	every     = time.Minute
	firstRun  = 30 * time.Second
	keep      = 50            // events kept
	mergeWith = 6 * time.Hour // a repeat of an event this recent updates it instead of adding one
)

// Event is something the job did, or found it couldn't fix.
type Event struct {
	Time    time.Time `json:"time" doc:"When it last happened"`
	App     string    `json:"app"`
	Message string    `json:"message"`
	OK      bool      `json:"ok" doc:"False when the fix didn't work and it needs you"`
	Count   int       `json:"count" doc:"How many times it happened (repeats within 6 hours are merged)"`
}

// Job runs the self-heal rounds and keeps their events in memory.
type Job struct {
	setup *setup.Service
	wirer *wiring.Wirer

	mu      sync.Mutex
	events  []Event // newest first
	lastRun time.Time
}

// New returns the job; start it with Run.
func New(s *setup.Service, w *wiring.Wirer) *Job { return &Job{setup: s, wirer: w} }

// Run runs a round every minute until ctx ends.
func (j *Job) Run(ctx context.Context) {
	t := time.NewTimer(firstRun)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		j.Once(ctx)
		t.Reset(every)
	}
}

// Once runs one round, unless a setup task is running (it may be restarting
// things on purpose).
func (j *Job) Once(ctx context.Context) {
	if j.setup.Running() != nil {
		return
	}
	qbitOK := j.setup.Heal(ctx, j.note)
	j.wirer.Heal(ctx, qbitOK, j.note)
	j.mu.Lock()
	j.lastRun = time.Now()
	j.mu.Unlock()
}

func (j *Job) note(app, msg string, ok bool) {
	slog.Info("self-heal", "app", app, "ok", ok, "message", msg)
	j.mu.Lock()
	defer j.mu.Unlock()
	now := time.Now()
	if i := slices.IndexFunc(j.events, func(e Event) bool {
		return e.App == app && e.Message == msg && now.Sub(e.Time) < mergeWith
	}); i >= 0 {
		e := j.events[i]
		e.Time, e.OK = now, ok
		e.Count++
		j.events = append([]Event{e}, slices.Delete(j.events, i, i+1)...)
		return
	}
	j.events = append([]Event{{Time: now, App: app, Message: msg, OK: ok, Count: 1}}, j.events...)
	if len(j.events) > keep {
		j.events = j.events[:keep]
	}
}

// Events returns the recent events, newest first, and when the last round ran.
func (j *Job) Events() ([]Event, time.Time) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.events), j.lastRun
}
