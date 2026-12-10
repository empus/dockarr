package heal

import (
	"context"
	"log/slog"
	"time"

	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/wiring"
)

const (
	healthEvery = 5 * time.Minute
	eventsKept  = 90 * 24 * time.Hour // events over for longer are removed
	pruneEvery  = time.Hour
	source      = "heal"
	healthOf    = "health/" // + the app's name: what its own health check reports
)

// keep stores an event in the event log; the log is a record, so a failure
// is only logged. fixed closes the app's open problems first.
func (j *Job) keep(app, kind, msg string, fixed bool) {
	if j.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if fixed {
		if _, err := j.store.CloseEvents(ctx, source, app); err != nil {
			slog.Warn("event not stored", "err", err)
		}
	}
	e := store.Event{App: app, Kind: kind, Source: source, Message: msg, Open: kind == store.EventProblem}
	if _, _, err := j.store.AddEvent(ctx, e, mergeWith); err != nil {
		slog.Warn("event not stored", "err", err)
	}
}

// startEvents closes the problems left open when dockarr stopped: the
// watchers start afresh and report again, within a few minutes, what's
// still wrong, which reopens the same event.
func (j *Job) startEvents(ctx context.Context) {
	if j.store == nil {
		return
	}
	if _, err := j.store.CloseEvents(ctx, source, ""); err != nil {
		slog.Warn("events not closed", "err", err)
	}
}

// housekeep, at most every pruneEvery, removes old events, and, every
// healthEvery, records what the apps' own health checks report.
func (j *Job) housekeep(ctx context.Context) {
	if j.store == nil {
		return
	}
	now := time.Now()
	if now.Sub(j.pruned) >= pruneEvery {
		j.pruned = now
		if err := j.store.PruneEvents(ctx, now.Add(-eventsKept)); err != nil {
			slog.Warn("old events not removed", "err", err)
		}
	}
	if now.Sub(j.checked) >= healthEvery {
		j.checked = now
		j.watchHealth(ctx, j.wirer.AppHealth(ctx))
	}
}

// watchHealth keeps each app's open health events in step with what its
// health check reports now, and sends what starts and stops being an error.
func (j *Job) watchHealth(ctx context.Context, apps map[string][]wiring.Issue) {
	for app, issues := range apps {
		open := make([]store.Event, len(issues))
		for i, is := range issues {
			open[i] = store.Event{App: app, Kind: store.EventWarning, Message: is.Message}
			if is.Error {
				open[i].Kind = store.EventProblem
			}
		}
		opened, closed, err := j.store.SyncEvents(ctx, healthOf+app, open, mergeWith)
		if err != nil {
			slog.Warn("app health not stored", "app", app, "err", err)
			continue
		}
		for _, e := range opened {
			if e.Kind == store.EventProblem && e.Count == 1 && j.notify != nil {
				go j.send(notify.Message{Kind: notify.Problem, Title: app, Text: e.Message})
			}
		}
		for _, e := range closed {
			if e.Kind == store.EventProblem && j.notify != nil {
				go j.send(notify.Message{Kind: notify.Fixed, Title: app, Text: "No longer reported: " + e.Message})
			}
		}
	}
}
