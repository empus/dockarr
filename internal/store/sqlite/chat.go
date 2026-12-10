package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/store/sqlite/sqlitedb"
)

// auditKept is how many audit records each bot keeps.
const auditKept = 1000

func (s *Store) ChatBots(ctx context.Context) ([]store.ChatBot, error) {
	rows, err := s.q.ChatBots(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]store.ChatBot, len(rows))
	for i, r := range rows {
		out[i] = store.ChatBot{ID: r.ID, Name: r.Name, Enabled: r.Enabled, Config: r.Config, Secrets: r.Secrets, Updated: time.Unix(r.UpdatedAt, 0)}
	}
	return out, nil
}

func (s *Store) CreateChatBot(ctx context.Context, b store.ChatBot) (int64, error) {
	id, err := s.q.CreateChatBot(ctx, sqlitedb.CreateChatBotParams{Name: b.Name, Enabled: b.Enabled, Config: b.Config, Secrets: b.Secrets})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, store.ErrExists
	}
	return id, err
}

func (s *Store) UpdateChatBot(ctx context.Context, b store.ChatBot) error {
	n, err := s.q.UpdateChatBot(ctx, sqlitedb.UpdateChatBotParams{Name: b.Name, Enabled: b.Enabled, Config: b.Config, Secrets: b.Secrets, ID: b.ID})
	return rowsChanged(n, unique(err))
}

func (s *Store) DeleteChatBot(ctx context.Context, id int64) error {
	n, err := s.q.DeleteChatBot(ctx, id)
	return rowsChanged(n, err)
}

func (s *Store) ChatUsers(ctx context.Context, botID int64) ([]store.ChatUser, error) {
	rows, err := s.q.ChatUsers(ctx, botID)
	if err != nil {
		return nil, err
	}
	out := make([]store.ChatUser, len(rows))
	for i, r := range rows {
		out[i] = store.ChatUser(r)
	}
	return out, nil
}

func (s *Store) CreateChatUser(ctx context.Context, u store.ChatUser) (int64, error) {
	id, err := s.q.CreateChatUser(ctx, sqlitedb.CreateChatUserParams{BotID: u.BotID, Handle: u.Handle, Data: u.Data})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, store.ErrExists
	}
	return id, err
}

func (s *Store) UpdateChatUser(ctx context.Context, u store.ChatUser) error {
	n, err := s.q.UpdateChatUser(ctx, sqlitedb.UpdateChatUserParams{Handle: u.Handle, Data: u.Data, ID: u.ID, BotID: u.BotID})
	return rowsChanged(n, unique(err))
}

func (s *Store) DeleteChatUser(ctx context.Context, botID, id int64) error {
	n, err := s.q.DeleteChatUser(ctx, sqlitedb.DeleteChatUserParams{ID: id, BotID: botID})
	return rowsChanged(n, err)
}

func (s *Store) AddChatAudit(ctx context.Context, a store.ChatAudit) error {
	err := s.q.AddChatAudit(ctx, sqlitedb.AddChatAuditParams{BotID: a.BotID, At: a.Time.Unix(), Who: a.Who, Command: a.Command, Result: a.Result})
	if err != nil {
		return err
	}
	return s.q.TrimChatAudit(ctx, sqlitedb.TrimChatAuditParams{Bot: a.BotID, Keep: auditKept})
}

func (s *Store) ChatAuditLog(ctx context.Context, botID int64, limit int) ([]store.ChatAudit, error) {
	rows, err := s.q.ChatAudit(ctx, sqlitedb.ChatAuditParams{BotID: botID, Limit: int64(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]store.ChatAudit, len(rows))
	for i, r := range rows {
		out[i] = store.ChatAudit{ID: r.ID, BotID: r.BotID, Time: time.Unix(r.At, 0), Who: r.Who, Command: r.Command, Result: r.Result}
	}
	return out, nil
}

// rowsChanged turns an update or delete that touched no row into ErrNotFound.
func rowsChanged(n int64, err error) error {
	if err == nil && n == 0 {
		return store.ErrNotFound
	}
	return err
}

// unique turns a uniqueness violation into ErrExists.
func unique(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return store.ErrExists
	}
	return err
}
