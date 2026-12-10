package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/requests"
	"github.com/empus/dockarr/internal/store"
)

// UserView is a bot user as the API shows it.
type UserView struct {
	BotUser
	SeerrMissing bool `json:"seerrMissing" doc:"The linked Seerr user no longer exists: relink it"`
}

// Users lists a bot's users, flagging Seerr links that no longer work.
func (m *Manager) Users(ctx context.Context, botID int64) ([]UserView, error) {
	b, err := m.bot(botID)
	if err != nil {
		return nil, err
	}
	seerr, serr := m.SeerrUsers(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]UserView, len(b.users))
	for i, u := range b.users {
		out[i] = UserView{BotUser: u}
		if serr == nil {
			out[i].SeerrMissing = !slices.ContainsFunc(seerr, func(s requests.SeerrUser) bool { return s.ID == u.SeerrID })
		}
	}
	return out, nil
}

// normalise fills in a user's Seerr name and tidies their lists.
func (m *Manager) normalise(ctx context.Context, d *UserData) error {
	if err := d.Validate(); err != nil {
		return &InputError{err.Error()}
	}
	users, err := m.SeerrUsers(ctx)
	if err != nil {
		return inputErr("can't check the Seerr user: %v", err)
	}
	i := slices.IndexFunc(users, func(s requests.SeerrUser) bool { return s.ID == d.SeerrID })
	if i < 0 {
		return inputErr("Seerr has no user %d", d.SeerrID)
	}
	d.SeerrName = users[i].DisplayName
	d.Accounts = slices.Compact(d.Accounts)
	if d.AutoOp == nil {
		d.AutoOp = []string{}
	}
	if d.AutoVoice == nil {
		d.AutoVoice = []string{}
	}
	return nil
}

// accountTaken reports a handle of another user with one of accounts.
func (b *bot) accountTaken(accounts []string, except int64) string {
	for _, u := range b.users {
		if u.ID == except {
			continue
		}
		for _, a := range accounts {
			if slices.ContainsFunc(u.Accounts, func(x string) bool { return strings.EqualFold(x, a) }) {
				return u.Handle
			}
		}
	}
	return ""
}

// CreateUser adds a user to a bot.
func (m *Manager) CreateUser(ctx context.Context, botID int64, handle string, d UserData) (BotUser, error) {
	b, err := m.bot(botID)
	if err != nil {
		return BotUser{}, err
	}
	if !ValidHandle(handle) {
		return BotUser{}, inputErr("a handle is 1–32 letters, digits and _ - [ ] \\ ^ { } | ` .")
	}
	if err := m.normalise(ctx, &d); err != nil {
		return BotUser{}, err
	}
	b.mu.Lock()
	taken := b.accountTaken(d.Accounts, 0)
	b.mu.Unlock()
	if taken != "" {
		return BotUser{}, inputErr("%s already has one of those accounts", taken)
	}
	raw, _ := json.Marshal(d)
	id, err := m.d.Store.CreateChatUser(ctx, store.ChatUser{BotID: botID, Handle: handle, Data: string(raw)})
	if errors.Is(err, store.ErrExists) {
		return BotUser{}, inputErr("this bot already has a user called %s", handle)
	} else if err != nil {
		return BotUser{}, fmt.Errorf("save user: %w", err)
	}
	u := BotUser{ID: id, Handle: handle, UserData: d}
	b.mu.Lock()
	b.users = append(b.users, u)
	sortBy(b.users, func(u BotUser) string { return strings.ToLower(u.Handle) })
	b.mu.Unlock()
	return u, nil
}

// UpdateUser replaces a user's handle and details.
func (m *Manager) UpdateUser(ctx context.Context, botID, id int64, handle string, d UserData) (BotUser, error) {
	b, err := m.bot(botID)
	if err != nil {
		return BotUser{}, err
	}
	if !ValidHandle(handle) {
		return BotUser{}, inputErr("a handle is 1–32 letters, digits and _ - [ ] \\ ^ { } | ` .")
	}
	if err := m.normalise(ctx, &d); err != nil {
		return BotUser{}, err
	}
	b.mu.Lock()
	taken := b.accountTaken(d.Accounts, id)
	b.mu.Unlock()
	if taken != "" {
		return BotUser{}, inputErr("%s already has one of those accounts", taken)
	}
	raw, _ := json.Marshal(d)
	err = m.d.Store.UpdateChatUser(ctx, store.ChatUser{ID: id, BotID: botID, Handle: handle, Data: string(raw)})
	switch {
	case errors.Is(err, store.ErrExists):
		return BotUser{}, inputErr("this bot already has a user called %s", handle)
	case errors.Is(err, store.ErrNotFound):
		return BotUser{}, ErrNotFound
	case err != nil:
		return BotUser{}, fmt.Errorf("save user: %w", err)
	}
	u := BotUser{ID: id, Handle: handle, UserData: d}
	b.mu.Lock()
	for i := range b.users {
		if b.users[i].ID == id {
			b.users[i] = u
		}
	}
	sortBy(b.users, func(u BotUser) string { return strings.ToLower(u.Handle) })
	b.mu.Unlock()
	return u, nil
}

// DeleteUser removes a user from a bot.
func (m *Manager) DeleteUser(ctx context.Context, botID, id int64) error {
	b, err := m.bot(botID)
	if err != nil {
		return err
	}
	if err := m.d.Store.DeleteChatUser(ctx, botID, id); errors.Is(err, store.ErrNotFound) {
		return ErrNotFound
	} else if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	b.mu.Lock()
	b.users = slices.DeleteFunc(b.users, func(u BotUser) bool { return u.ID == id })
	b.mu.Unlock()
	return nil
}

// findSeerrUser matches a Seerr user by display name, Plex username, user
// name, email or ID. More than one match is an error listing them.
func (m *Manager) findSeerrUser(ctx context.Context, q string) (requests.SeerrUser, error) {
	users, err := m.SeerrUsers(ctx)
	if err != nil {
		return requests.SeerrUser{}, err
	}
	var hits []requests.SeerrUser
	for _, u := range users {
		if strings.EqualFold(u.DisplayName, q) || strings.EqualFold(u.Plex, q) || strings.EqualFold(u.Username, q) ||
			strings.EqualFold(u.Email, q) || fmt.Sprint(u.ID) == q {
			hits = append(hits, u)
		}
	}
	if len(hits) == 0 { // then a partial match
		for _, u := range users {
			if strings.Contains(strings.ToLower(u.DisplayName+" "+u.Email+" "+u.Plex), strings.ToLower(q)) {
				hits = append(hits, u)
			}
		}
	}
	switch len(hits) {
	case 0:
		return requests.SeerrUser{}, errorf("no Seerr user matches %q", q)
	case 1:
		return hits[0], nil
	}
	var names []string
	for _, h := range hits[:min(len(hits), 6)] {
		names = append(names, fmt.Sprintf("%s (%d)", h.DisplayName, h.ID))
	}
	return requests.SeerrUser{}, errorf("%q matches %d Seerr users: %s. Give the ID or email.", q, len(hits), strings.Join(names, ", "))
}
