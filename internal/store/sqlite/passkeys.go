package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/store/sqlite/sqlitedb"
)

func (s *Store) UserByID(ctx context.Context, id int64) (store.User, error) {
	r, err := s.q.UserByID(ctx, id)
	return store.User(r), notFound(err)
}

func (s *Store) CreatePasskey(ctx context.Context, p store.Passkey) error {
	return s.q.CreatePasskey(ctx, sqlitedb.CreatePasskeyParams{
		ID: p.ID, UserID: p.UserID, Name: p.Name, Credential: p.Credential,
	})
}

func (s *Store) PasskeysByUser(ctx context.Context, userID int64) ([]store.Passkey, error) {
	rows, err := s.q.PasskeysByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]store.Passkey, len(rows))
	for i, r := range rows {
		out[i] = store.Passkey{
			ID: r.ID, UserID: r.UserID, Name: r.Name, Credential: r.Credential,
			CreatedAt: time.Unix(r.CreatedAt, 0),
		}
		if r.LastUsedAt.Valid {
			out[i].LastUsedAt = time.Unix(r.LastUsedAt.Int64, 0)
		}
	}
	return out, nil
}

func (s *Store) TouchPasskey(ctx context.Context, id, credential []byte, used time.Time) error {
	return s.q.TouchPasskey(ctx, sqlitedb.TouchPasskeyParams{
		ID: id, Credential: credential, LastUsedAt: sql.NullInt64{Int64: used.Unix(), Valid: true},
	})
}

func (s *Store) DeletePasskey(ctx context.Context, userID int64, id []byte) error {
	n, err := s.q.DeletePasskey(ctx, sqlitedb.DeletePasskeyParams{ID: id, UserID: userID})
	if err == nil && n == 0 {
		return store.ErrNotFound
	}
	return err
}
