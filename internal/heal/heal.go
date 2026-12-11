// Package heal is dockarr's self-heal job. Every minute it repairs what
// commonly breaks a running stack after a VPN blip or a restart, and only
// what it can confirm: it keeps the VPN on its pinned server, keeps
// qBittorrent on gluetun's network and the VPN's port, asks trackers again
// for stalled torrents, clears the backoff Sonarr, Radarr and Prowlarr put
// on download clients and indexers once their dependency works again, and
// turns on new Live TV channels in Plex. It tells you about downloads Sonarr
// and Radarr hold for a manual import (imports.go). It pauses downloads while the
// scratch disk is too full (setup/guard.go). It watches the apps' health and
// how full the data share is (setup/storage.go) and the NAS's health
// (setup/nas_monitor.go), and sends what it can't fix
// to Discord and Pushover (notify.go).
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

	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/store"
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

// Job runs the self-heal rounds. It keeps their recent events in memory
// for the Overview and stores every event in the event log (events.go).
type Job struct {
	setup  *setup.Service
	wirer  *wiring.Wirer
	notify func(context.Context, notify.Message) error // nil sends nothing
	dl     Downloads
	store  store.Store // nil stores nothing

	pruned, checked time.Time // when old events were last removed, and the apps' health checks read

	round   sync.Mutex // held while a round runs
	mu      sync.Mutex
	events  []Event // newest first
	lastRun time.Time
	told    map[string]bool // app + message of each problem sent and not over yet
	held    map[string]bool // downloads held for a manual import, already sent
}

// New returns the job; start it with Run.
func New(s *setup.Service, w *wiring.Wirer, d Downloads, st store.Store) *Job {
	return &Job{setup: s, wirer: w, notify: s.Notify, dl: d, store: st}
}

// Run runs a round every minute until ctx ends.
func (j *Job) Run(ctx context.Context) {
	j.startEvents(ctx)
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
// things on purpose) or another round is. A backup doesn't stop it: it can
// take long, and self-heal leaves the app it stopped alone. It reports
// whether it ran.
func (j *Job) Once(ctx context.Context) bool {
	if r := j.setup.Running(); (r != nil && !(r.Step == "backups" && r.Action == "backup")) || !j.round.TryLock() {
		return false
	}
	defer j.round.Unlock()
	j.setup.WatchApps(ctx, j.note)
	j.setup.WatchShare(ctx, j.dl, j.storageNote)
	j.setup.TidyHelpers(ctx)
	j.setup.WatchStorage(ctx, j.storageNote)
	j.setup.WatchNAS(ctx, j.storageNote)
	j.setup.Guard(ctx, j.dl, j.storageNote)
	j.watchImports(ctx)
	j.clearImported(ctx)
	qbitOK := j.setup.Heal(ctx, j.note)
	j.wirer.Heal(ctx, qbitOK, j.setup.Wired(ctx), j.note)
	j.wirer.WatchAnswers(ctx, j.note)
	j.housekeep(ctx)
	j.mu.Lock()
	j.lastRun = time.Now()
	j.mu.Unlock()
	return true
}

// note records an app's event; the VPN's are about the VPN.
func (j *Job) note(app, msg string, ok bool) {
	topic := ""
	if app == "VPN" {
		topic = notify.TopicVPN
	}
	j.noteTopic(topic, app, msg, ok)
}

// storageNote records an event about the share, scratch disk or NAS.
func (j *Job) storageNote(app, msg string, ok bool) { j.noteTopic(notify.TopicStorage, app, msg, ok) }

func (j *Job) noteTopic(topic, app, msg string, ok bool) {
	slog.Info("self-heal", "app", app, "ok", ok, "message", msg)
	j.mu.Lock()
	fresh := j.record(app, msg, ok)
	kind, send := j.alert(app, msg, ok, fresh)
	j.mu.Unlock()
	switch {
	case !ok:
		j.keep(app, store.EventProblem, msg, false)
	case kind == notify.Fixed:
		j.keep(app, store.EventFixed, msg, true)
	default:
		j.keep(app, store.EventRepair, msg, false)
	}
	if send && j.notify != nil {
		go j.send(notify.Message{Kind: kind, Title: app, Text: msg, Topic: topic})
	}
}

// record adds an event, or updates a recent one with the same message, and
// reports whether it's new. Call with mu held.
func (j *Job) record(app, msg string, ok bool) (fresh bool) {
	now := time.Now()
	if i := slices.IndexFunc(j.events, func(e Event) bool {
		return e.App == app && e.Message == msg && now.Sub(e.Time) < mergeWith
	}); i >= 0 {
		e := j.events[i]
		e.Time, e.OK = now, ok
		e.Count++
		j.events = append([]Event{e}, slices.Delete(j.events, i, i+1)...)
		return false
	}
	j.events = append([]Event{{Time: now, App: app, Message: msg, OK: ok, Count: 1}}, j.events...)
	if len(j.events) > keep {
		j.events = j.events[:keep]
	}
	return true
}

// Events returns the recent events, newest first, and when the last round ran.
func (j *Job) Events() ([]Event, time.Time) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.events), j.lastRun
}
