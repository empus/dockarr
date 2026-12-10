// Package sqlite implements store.Store on SQLite (pure Go, no cgo).
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/store/sqlite/sqlitedb"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// Store is the SQLite implementation of store.Store.
type Store struct {
	db *sql.DB
	q  *sqlitedb.Queries
}

var _ store.Store = (*Store)(nil)

// Open creates or opens the database at path and brings its schema up to date.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // one writer; avoids SQLITE_BUSY under concurrent requests
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Password hashes and passkeys: owner only. WAL files inherit this mode.
	if err := os.Chmod(path, 0o600); err != nil {
		db.Close()
		return nil, fmt.Errorf("protect the database: %w", err)
	}
	if err := upgrade(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, q: sqlitedb.New(db)}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	n, err := s.q.CountUsers(ctx)
	return int(n), err
}

func (s *Store) CreateFirstAdmin(ctx context.Context, username, passwordHash string) (int64, error) {
	id, err := s.q.CreateFirstAdmin(ctx, sqlitedb.CreateFirstAdminParams{Username: username, PasswordHash: passwordHash})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, store.ErrSetupDone
	}
	return id, err
}

func (s *Store) UserByUsername(ctx context.Context, username string) (store.User, error) {
	r, err := s.q.UserByUsername(ctx, username)
	return store.User(r), notFound(err)
}

func (s *Store) CreateSession(ctx context.Context, tokenHash string, userID int64, expires time.Time) error {
	return s.q.CreateSession(ctx, sqlitedb.CreateSessionParams{TokenHash: tokenHash, UserID: userID, ExpiresAt: expires.Unix()})
}

func (s *Store) SessionUser(ctx context.Context, tokenHash string) (store.User, error) {
	r, err := s.q.SessionUser(ctx, sqlitedb.SessionUserParams{TokenHash: tokenHash, Now: time.Now().Unix()})
	return store.User(r), notFound(err)
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	return s.q.DeleteSession(ctx, tokenHash)
}

func (s *Store) DeleteOtherSessions(ctx context.Context, userID int64, keep string) (int64, error) {
	return s.q.DeleteOtherSessions(ctx, sqlitedb.DeleteOtherSessionsParams{UserID: userID, Keep: keep})
}

func (s *Store) SetPassword(ctx context.Context, userID int64, hash string) error {
	n, err := s.q.SetPassword(ctx, sqlitedb.SetPasswordParams{PasswordHash: hash, ID: userID})
	if err == nil && n == 0 {
		return store.ErrNotFound
	}
	return err
}

func (s *Store) PurgeExpiredSessions(ctx context.Context) error {
	return s.q.PurgeExpiredSessions(ctx, time.Now().Unix())
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return store.ErrNotFound
	}
	return err
}
