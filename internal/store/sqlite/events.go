package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/store/sqlite/sqlitedb"
)

func (s *Store) AddEvent(ctx context.Context, e store.Event, merge time.Duration) (store.Event, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return e, false, err
	}
	defer tx.Rollback()
	e, fresh, err := addEvent(ctx, s.q.WithTx(tx), e, merge)
	if err != nil {
		return e, false, err
	}
	return e, fresh, tx.Commit()
}

func addEvent(ctx context.Context, q *sqlitedb.Queries, e store.Event, merge time.Duration) (store.Event, bool, error) {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	at := e.Time.UnixMilli()
	if merge > 0 {
		r, err := q.RecentEvent(ctx, sqlitedb.RecentEventParams{App: e.App, Kind: e.Kind, Source: e.Source,
			Message: e.Message, Actor: e.Actor, At: e.Time.Add(-merge).UnixMilli()})
		switch {
		case err == nil:
			if err := q.BumpEvent(ctx, sqlitedb.BumpEventParams{At: at, Open: e.Open, ID: r.ID}); err != nil {
				return e, false, err
			}
			e.ID, e.Count = r.ID, int(r.Count)+1
			return e, false, nil
		case !errors.Is(err, sql.ErrNoRows):
			return e, false, err
		}
	}
	id, err := q.InsertEvent(ctx, sqlitedb.InsertEventParams{At: at, App: e.App, Kind: e.Kind, Source: e.Source,
		Message: e.Message, Actor: e.Actor, Open: e.Open})
	e.ID, e.Count = id, 1
	return e, err == nil, err
}

func (s *Store) CloseEvents(ctx context.Context, source, app string) (int64, error) {
	return s.q.CloseAppEvents(ctx, sqlitedb.CloseAppEventsParams{Source: source, App: app})
}

func (s *Store) CloseEvent(ctx context.Context, id int64) error {
	return rowsChanged(s.q.CloseEvent(ctx, id))
}

func (s *Store) SyncEvents(ctx context.Context, source string, open []store.Event, merge time.Duration) (opened, closed []store.Event, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)
	rows, err := q.Events(ctx, sqlitedb.EventsParams{Source: source, OnlyOpen: true, Before: math.MaxInt64, Lim: math.MaxInt32})
	if err != nil {
		return nil, nil, err
	}
	key := func(e store.Event) string { return e.App + "\x00" + e.Kind + "\x00" + e.Message }
	was := map[string]store.Event{}
	for _, r := range rows {
		e := event(r)
		was[key(e)] = e
	}
	for _, e := range open {
		e.Source, e.Open = source, true
		if _, ok := was[key(e)]; ok {
			delete(was, key(e))
			continue
		}
		if e, _, err = addEvent(ctx, q, e, merge); err != nil {
			return nil, nil, err
		}
		opened = append(opened, e)
	}
	for _, e := range was {
		if _, err := q.CloseEvent(ctx, e.ID); err != nil {
			return nil, nil, err
		}
		e.Open = false
		closed = append(closed, e)
	}
	return opened, closed, tx.Commit()
}

func (s *Store) Events(ctx context.Context, q store.EventQuery) ([]store.Event, error) {
	p := sqlitedb.EventsParams{App: q.App, Source: q.Source, OnlyOpen: q.Open, Before: math.MaxInt64, Lim: int64(q.Limit)}
	if len(q.Kinds) > 0 {
		p.Kinds = "," + strings.Join(q.Kinds, ",") + ","
	}
	if !q.Before.IsZero() {
		p.Before = q.Before.UnixMilli()
	}
	if p.Lim <= 0 {
		p.Lim = 50
	}
	rows, err := s.q.Events(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]store.Event, len(rows))
	for i, r := range rows {
		out[i] = event(r)
	}
	return out, nil
}

func event(r sqlitedb.Event) store.Event {
	return store.Event{ID: r.ID, Time: time.UnixMilli(r.At), App: r.App, Kind: r.Kind, Source: r.Source,
		Message: r.Message, Actor: r.Actor, Count: int(r.Count), Open: r.Open}
}

func (s *Store) EventsSeen(ctx context.Context, userID int64) (int64, error) {
	id, err := s.q.EventsSeen(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func (s *Store) SetEventsSeen(ctx context.Context, userID, id int64) error {
	return s.q.SetEventsSeen(ctx, sqlitedb.SetEventsSeenParams{UserID: userID, SeenID: id})
}

func (s *Store) CountEventsAfter(ctx context.Context, id int64, kind string) (int, error) {
	n, err := s.q.CountEventsAfter(ctx, sqlitedb.CountEventsAfterParams{ID: id, Kind: kind})
	return int(n), err
}

func (s *Store) LastEventID(ctx context.Context) (int64, error) { return s.q.LastEventID(ctx) }

func (s *Store) PruneEvents(ctx context.Context, before time.Time) error {
	return s.q.PruneEvents(ctx, before.UnixMilli())
}
