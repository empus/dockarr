package sqlite

import (
	"context"
	"time"

	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/store/sqlite/sqlitedb"
)

const day = 24 * 60 * 60

func (s *Store) SaveShareUsage(ctx context.Context, u store.ShareUsage) error {
	return s.q.PutShareUsage(ctx, sqlitedb.PutShareUsageParams{Day: u.Day.Unix() / day, Used: u.Used, Total: u.Total})
}

func (s *Store) ShareUsageSince(ctx context.Context, since time.Time) ([]store.ShareUsage, error) {
	rows, err := s.q.ShareUsageSince(ctx, since.Unix()/day)
	if err != nil {
		return nil, err
	}
	out := make([]store.ShareUsage, len(rows))
	for i, r := range rows {
		out[i] = store.ShareUsage{Day: time.Unix(r.Day*day, 0).UTC(), Used: r.Used, Total: r.Total}
	}
	return out, nil
}
