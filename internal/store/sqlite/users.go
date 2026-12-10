package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/store/sqlite/sqlitedb"
)

func (s *Store) UserByID(ctx context.Context, id int64) (store.User, error) {
	r, err := s.q.UserByID(ctx, id)
	return store.User(r), notFound(err)
}

func (s *Store) Users(ctx context.Context) ([]store.User, error) {
	rows, err := s.q.Users(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]store.User, len(rows))
	for i, r := range rows {
		out[i] = store.User(r)
	}
	return out, nil
}

func (s *Store) CreateUser(ctx context.Context, username, passwordHash, role string) (int64, error) {
	id, err := s.q.CreateUser(ctx, sqlitedb.CreateUserParams{Username: username, PasswordHash: passwordHash, Role: role})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, store.ErrExists
	}
	return id, err
}

func (s *Store) SetRole(ctx context.Context, userID int64, role string) error {
	n, err := s.q.SetRole(ctx, sqlitedb.SetRoleParams{Role: role, ID: userID})
	return s.changed(ctx, userID, n, err)
}

func (s *Store) DeleteUser(ctx context.Context, userID int64) error {
	n, err := s.q.DeleteUser(ctx, userID)
	return s.changed(ctx, userID, n, err)
}

// changed explains a guarded change to userID that touched n rows: nothing
// changed because the user is missing, or because it was the last admin.
func (s *Store) changed(ctx context.Context, userID, n int64, err error) error {
	if err != nil || n > 0 {
		return err
	}
	if _, err := s.UserByID(ctx, userID); err != nil {
		return err
	}
	return store.ErrLastAdmin
}
