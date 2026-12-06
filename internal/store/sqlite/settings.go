package sqlite

import (
	"context"
	"fmt"

	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/store/sqlite/sqlitedb"
)

func (s *Store) Settings(ctx context.Context) ([]store.Setting, error) {
	rows, err := s.q.ListSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]store.Setting, len(rows))
	for i, r := range rows {
		out[i] = store.Setting(r)
	}
	return out, nil
}

func (s *Store) SaveSettings(ctx context.Context, put []store.Setting, del []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := s.q.WithTx(tx)
	for _, st := range put {
		if err := q.PutSetting(ctx, sqlitedb.PutSettingParams(st)); err != nil {
			return fmt.Errorf("save setting %s: %w", st.Key, err)
		}
	}
	for _, k := range del {
		if err := q.DeleteSetting(ctx, k); err != nil {
			return fmt.Errorf("delete setting %s: %w", k, err)
		}
	}
	return tx.Commit()
}
