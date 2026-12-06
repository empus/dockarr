package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/golang-migrate/migrate/v4"
	migratesqlite "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed schema.sql
var masterSchema string

//go:embed migrations/*.sql
var migrations embed.FS

// upgrade brings db to the latest schema version.
//
//   - Fresh database: load the master schema.sql in one transaction, then
//     record the latest migration version as applied.
//   - Existing database: apply any pending migrations in order.
func upgrade(ctx context.Context, db *sql.DB) error {
	m, err := newMigrator(db)
	if err != nil {
		return err
	}
	// Deliberately no m.Close(): it would close db, which the caller owns.

	_, dirty, err := m.Version()
	switch {
	case errors.Is(err, migrate.ErrNilVersion):
		return bootstrap(ctx, db, m)
	case err != nil:
		return fmt.Errorf("read schema version: %w", err)
	case dirty:
		return errors.New("database schema is dirty (a migration failed part-way); restore a backup or fix it manually")
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

func newMigrator(db *sql.DB) (*migrate.Migrate, error) {
	src, err := iofs.New(migrations, "migrations")
	if err != nil {
		return nil, fmt.Errorf("load migrations: %w", err)
	}
	drv, err := migratesqlite.WithInstance(db, &migratesqlite.Config{})
	if err != nil {
		return nil, fmt.Errorf("migration driver: %w", err)
	}
	return migrate.NewWithInstance("iofs", src, "sqlite", drv)
}

func bootstrap(ctx context.Context, db *sql.DB, m *migrate.Migrate) error {
	latest, err := latestVersion()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, masterSchema); err != nil {
		tx.Rollback()
		return fmt.Errorf("load master schema: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return m.Force(int(latest))
}

// latestVersion is the highest migration version embedded in the binary.
func latestVersion() (uint, error) {
	src, err := iofs.New(migrations, "migrations")
	if err != nil {
		return 0, err
	}
	defer src.Close()
	v, err := src.First()
	if err != nil {
		return 0, fmt.Errorf("no migrations: %w", err)
	}
	for {
		next, err := src.Next(v)
		if errors.Is(err, fs.ErrNotExist) {
			return v, nil
		}
		if err != nil {
			return 0, err
		}
		v = next
	}
}
