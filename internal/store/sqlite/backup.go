package sqlite

import (
	"context"
	"errors"
	"fmt"

	"modernc.org/sqlite"
)

// Backup implements store.Store with SQLite's online backup, which copies a
// consistent snapshot while dockarr keeps running.
func (s *Store) Backup(ctx context.Context, path string) error {
	c, err := s.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("back up the database: %w", err)
	}
	defer c.Close()
	return c.Raw(func(dc any) error {
		src, ok := dc.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("back up the database: the driver can't")
		}
		b, err := src.NewBackup(path)
		if err != nil {
			return fmt.Errorf("back up the database: %w", err)
		}
		for {
			more, err := b.Step(-1)
			if err != nil {
				b.Finish()
				return fmt.Errorf("back up the database: %w", err)
			}
			if !more {
				return b.Finish()
			}
		}
	})
}
