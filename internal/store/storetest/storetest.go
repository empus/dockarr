// Package storetest is the behaviour contract every store.Store engine must
// pass. Each engine's tests call Run with a fresh, empty store.
package storetest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/store"
)

// Run exercises s, which must be empty, against the store.Store contract.
func Run(t *testing.T, s store.Store) {
	ctx := context.Background()

	n, err := s.CountUsers(ctx)
	if err != nil || n != 0 {
		t.Fatalf("CountUsers on empty store = %d, %v", n, err)
	}
	if _, err := s.UserByUsername(ctx, "nobody"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UserByUsername(missing) err = %v, want ErrNotFound", err)
	}

	id, err := s.CreateFirstAdmin(ctx, "Admin", "hash")
	if err != nil {
		t.Fatalf("CreateFirstAdmin: %v", err)
	}
	if _, err := s.CreateFirstAdmin(ctx, "other", "hash"); !errors.Is(err, store.ErrSetupDone) {
		t.Fatalf("second CreateFirstAdmin err = %v, want ErrSetupDone", err)
	}
	if n, _ := s.CountUsers(ctx); n != 1 {
		t.Fatalf("CountUsers = %d, want 1", n)
	}

	u, err := s.UserByUsername(ctx, "admin") // case-insensitive
	if err != nil {
		t.Fatalf("UserByUsername: %v", err)
	}
	want := store.User{ID: id, Username: "Admin", PasswordHash: "hash", Role: "admin"}
	if u != want {
		t.Fatalf("UserByUsername = %+v, want %+v", u, want)
	}

	if err := s.CreateSession(ctx, "live", id, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := s.CreateSession(ctx, "stale", id, time.Now().Add(-time.Hour)); err != nil {
		t.Fatalf("CreateSession(expired): %v", err)
	}
	if got, err := s.SessionUser(ctx, "live"); err != nil || got != want {
		t.Fatalf("SessionUser(live) = %+v, %v", got, err)
	}
	if _, err := s.SessionUser(ctx, "stale"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SessionUser(expired) err = %v, want ErrNotFound", err)
	}

	if err := s.PurgeExpiredSessions(ctx); err != nil {
		t.Fatalf("PurgeExpiredSessions: %v", err)
	}
	if _, err := s.SessionUser(ctx, "live"); err != nil {
		t.Fatalf("purge removed a live session: %v", err)
	}

	for _, tok := range []string{"other1", "other2"} {
		if err := s.CreateSession(ctx, tok, id, time.Now().Add(time.Hour)); err != nil {
			t.Fatalf("CreateSession(%s): %v", tok, err)
		}
	}
	if n, err := s.DeleteOtherSessions(ctx, id, "live"); err != nil || n != 2 {
		t.Fatalf("DeleteOtherSessions = %d, %v; want 2", n, err)
	}
	if _, err := s.SessionUser(ctx, "live"); err != nil {
		t.Fatalf("DeleteOtherSessions removed the kept session: %v", err)
	}
	if _, err := s.SessionUser(ctx, "other1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("other session survived: %v", err)
	}

	if err := s.DeleteSession(ctx, "live"); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := s.SessionUser(ctx, "live"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SessionUser after delete err = %v, want ErrNotFound", err)
	}

	if err := s.SetPassword(ctx, id, "new-hash"); err != nil {
		t.Fatalf("SetPassword: %v", err)
	}
	want.PasswordHash = "new-hash"
	if err := s.SetPassword(ctx, id+1, "x"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SetPassword(missing) err = %v, want ErrNotFound", err)
	}
	if got, err := s.UserByID(ctx, id); err != nil || got != want {
		t.Fatalf("UserByID = %+v, %v", got, err)
	}
	if _, err := s.UserByID(ctx, id+1); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UserByID(missing) err = %v, want ErrNotFound", err)
	}
	passkeys(t, s, id)
	settings(t, s)
	shareUsage(t, s)
	users(t, s, id)
	chat(t, s)
	events(t, s)
}

func shareUsage(t *testing.T, s store.Store) {
	ctx := context.Background()
	d1 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	d2 := d1.AddDate(0, 0, 1)
	for _, u := range []store.ShareUsage{{Day: d2, Used: 5, Total: 10}, {Day: d1, Used: 1, Total: 10}, {Day: d2, Used: 6, Total: 10}} {
		if err := s.SaveShareUsage(ctx, u); err != nil {
			t.Fatalf("SaveShareUsage: %v", err)
		}
	}
	got, err := s.ShareUsageSince(ctx, d1)
	want := []store.ShareUsage{{Day: d1, Used: 1, Total: 10}, {Day: d2, Used: 6, Total: 10}}
	if err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("ShareUsageSince = %+v, %v; want %+v", got, err, want)
	}
	if got, _ := s.ShareUsageSince(ctx, d2.Add(time.Hour)); len(got) != 1 || got[0] != want[1] {
		t.Fatalf("ShareUsageSince(later) = %+v", got)
	}
}

func settings(t *testing.T, s store.Store) {
	ctx := context.Background()
	if got, err := s.Settings(ctx); err != nil || len(got) != 0 {
		t.Fatalf("Settings on empty store = %v, %v", got, err)
	}
	put := []store.Setting{{Key: "b", Value: "2"}, {Key: "a", Value: "sealed", Secret: true}}
	if err := s.SaveSettings(ctx, put, nil); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	if err := s.SaveSettings(ctx, []store.Setting{{Key: "b", Value: "3"}}, []string{"a", "missing"}); err != nil {
		t.Fatalf("SaveSettings(update+delete): %v", err)
	}
	got, err := s.Settings(ctx)
	if err != nil || len(got) != 1 || got[0] != (store.Setting{Key: "b", Value: "3"}) {
		t.Fatalf("Settings = %+v, %v", got, err)
	}

	path := filepath.Join(t.TempDir(), "backup")
	if err := s.Backup(ctx, path); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Size() == 0 {
		t.Fatalf("Backup wrote %v, %v", fi, err)
	}
}

func passkeys(t *testing.T, s store.Store, userID int64) {
	ctx := context.Background()
	list := func() []store.Passkey {
		t.Helper()
		ps, err := s.PasskeysByUser(ctx, userID)
		if err != nil {
			t.Fatalf("PasskeysByUser: %v", err)
		}
		return ps
	}

	if ps := list(); len(ps) != 0 {
		t.Fatalf("new user has %d passkeys", len(ps))
	}
	for _, name := range []string{"laptop", "phone"} {
		p := store.Passkey{ID: []byte("id-" + name), UserID: userID, Name: name, Credential: []byte("{}")}
		if err := s.CreatePasskey(ctx, p); err != nil {
			t.Fatalf("CreatePasskey(%s): %v", name, err)
		}
	}
	ps := list()
	if len(ps) != 2 || ps[0].Name != "laptop" || ps[1].Name != "phone" || !ps[0].LastUsedAt.IsZero() || ps[0].CreatedAt.IsZero() {
		t.Fatalf("PasskeysByUser = %+v", ps)
	}

	used := time.Unix(time.Now().Unix(), 0)
	if err := s.TouchPasskey(ctx, []byte("id-phone"), []byte(`{"n":1}`), used); err != nil {
		t.Fatalf("TouchPasskey: %v", err)
	}
	if p := list()[1]; !p.LastUsedAt.Equal(used) || string(p.Credential) != `{"n":1}` {
		t.Fatalf("after TouchPasskey = %+v", p)
	}

	if err := s.DeletePasskey(ctx, userID+1, []byte("id-phone")); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DeletePasskey(other user) err = %v, want ErrNotFound", err)
	}
	if err := s.DeletePasskey(ctx, userID, []byte("id-phone")); err != nil {
		t.Fatalf("DeletePasskey: %v", err)
	}
	if ps := list(); len(ps) != 1 || ps[0].Name != "laptop" {
		t.Fatalf("after delete = %+v", ps)
	}
}
