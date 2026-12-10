package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/store"
)

func events(t *testing.T, s store.Store) {
	ctx := context.Background()
	userID, err := s.CreateUser(ctx, "events", "hash", "viewer")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if id, err := s.LastEventID(ctx); err != nil || id != 0 {
		t.Fatalf("LastEventID on empty store = %d, %v", id, err)
	}
	t0 := time.Now().Add(-time.Hour)
	p := store.Event{Time: t0, App: "Sonarr", Kind: store.EventProblem, Source: "heal", Message: "down", Open: true}
	first, fresh, err := s.AddEvent(ctx, p, 6*time.Hour)
	if err != nil || !fresh || first.ID == 0 || first.Count != 1 {
		t.Fatalf("AddEvent = %+v, %v, %v", first, fresh, err)
	}
	p.Time = t0.Add(time.Minute)
	again, fresh, err := s.AddEvent(ctx, p, 6*time.Hour)
	if err != nil || fresh || again.ID != first.ID || again.Count != 2 {
		t.Fatalf("AddEvent(repeat) = %+v, %v, %v", again, fresh, err)
	}
	if _, fresh, _ := s.AddEvent(ctx, p, 0); !fresh {
		t.Fatal("AddEvent without merge merged")
	}
	act := store.Event{App: "Radarr", Kind: store.EventAction, Source: "audit", Message: "Restart", Actor: "admin"}
	if _, _, err := s.AddEvent(ctx, act, 0); err != nil {
		t.Fatalf("AddEvent(action): %v", err)
	}

	all, err := s.Events(ctx, store.EventQuery{})
	if err != nil || len(all) != 3 || all[0].Kind != store.EventAction || all[0].Actor != "admin" {
		t.Fatalf("Events = %+v, %v", all, err)
	}
	if got, _ := s.Events(ctx, store.EventQuery{Kinds: []string{store.EventProblem, store.EventWarning}, Open: true}); len(got) != 2 {
		t.Fatalf("open problems = %+v", got)
	}
	if got, _ := s.Events(ctx, store.EventQuery{App: "Radarr"}); len(got) != 1 {
		t.Fatalf("Radarr's events = %+v", got)
	}
	if got, _ := s.Events(ctx, store.EventQuery{Before: all[0].Time, Limit: 1}); len(got) != 1 || got[0].ID == all[0].ID {
		t.Fatalf("older events = %+v", got)
	}

	if n, err := s.CloseEvents(ctx, "heal", "Sonarr"); err != nil || n != 2 {
		t.Fatalf("CloseEvents = %d, %v", n, err)
	}
	if got, _ := s.Events(ctx, store.EventQuery{Open: true}); len(got) != 0 {
		t.Fatalf("open after close = %+v", got)
	}

	if err := s.CloseEvent(ctx, 9999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("CloseEvent(missing) err = %v, want ErrNotFound", err)
	}
	if err := s.CloseEvent(ctx, first.ID); err != nil {
		t.Fatalf("CloseEvent: %v", err)
	}

	w := store.Event{App: "Sonarr", Kind: store.EventWarning, Message: "disk"}
	e := store.Event{App: "Sonarr", Kind: store.EventProblem, Message: "no client"}
	opened, closed, err := s.SyncEvents(ctx, "health", []store.Event{w, e}, time.Hour)
	if err != nil || len(opened) != 2 || len(closed) != 0 {
		t.Fatalf("SyncEvents = %+v, %+v, %v", opened, closed, err)
	}
	opened, closed, err = s.SyncEvents(ctx, "health", []store.Event{w}, time.Hour)
	if err != nil || len(opened) != 0 || len(closed) != 1 || closed[0].Message != "no client" {
		t.Fatalf("SyncEvents(one gone) = %+v, %+v, %v", opened, closed, err)
	}
	opened, _, _ = s.SyncEvents(ctx, "health", []store.Event{w, e}, time.Hour)
	if len(opened) != 1 || opened[0].Count != 2 {
		t.Fatalf("SyncEvents(back) = %+v, want it reopened", opened)
	}

	if id, _ := s.EventsSeen(ctx, userID); id != 0 {
		t.Fatalf("EventsSeen before any = %d", id)
	}
	last, _ := s.LastEventID(ctx)
	if err := s.SetEventsSeen(ctx, userID, last); err != nil {
		t.Fatalf("SetEventsSeen: %v", err)
	}
	_ = s.SetEventsSeen(ctx, userID, 1)
	if id, _ := s.EventsSeen(ctx, userID); id != last {
		t.Fatalf("EventsSeen = %d, want %d (it never moves back)", id, last)
	}
	if n, err := s.CountEventsAfter(ctx, first.ID, store.EventProblem); err != nil || n != 2 {
		t.Fatalf("CountEventsAfter = %d, %v", n, err)
	}

	if err := s.PruneEvents(ctx, time.Now().Add(time.Minute)); err != nil {
		t.Fatalf("PruneEvents: %v", err)
	}
	if got, _ := s.Events(ctx, store.EventQuery{}); len(got) != 2 {
		t.Fatalf("after prune = %+v, want only the open ones", got)
	}
}
