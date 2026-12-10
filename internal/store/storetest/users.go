package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/store"
)

// users checks managing accounts besides the first admin, adminID.
func users(t *testing.T, s store.Store, adminID int64) {
	ctx := context.Background()
	viewer, err := s.CreateUser(ctx, "Viewer", "vh", store.RoleViewer)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if _, err := s.CreateUser(ctx, "VIEWER", "x", store.RoleAdmin); !errors.Is(err, store.ErrExists) {
		t.Fatalf("CreateUser(taken name) err = %v, want ErrExists", err)
	}
	list, err := s.Users(ctx)
	want := []store.User{{ID: adminID, Username: "Admin", PasswordHash: "new-hash", Role: "admin"}, {ID: viewer, Username: "Viewer", PasswordHash: "vh", Role: "viewer"}}
	if err != nil || len(list) != 2 || list[0] != want[0] || list[1] != want[1] {
		t.Fatalf("Users = %+v, %v; want %+v", list, err, want)
	}

	// The only admin can't be demoted or removed.
	if err := s.SetRole(ctx, adminID, store.RoleOperator); !errors.Is(err, store.ErrLastAdmin) {
		t.Fatalf("SetRole(last admin) err = %v, want ErrLastAdmin", err)
	}
	if err := s.DeleteUser(ctx, adminID); !errors.Is(err, store.ErrLastAdmin) {
		t.Fatalf("DeleteUser(last admin) err = %v, want ErrLastAdmin", err)
	}
	if err := s.SetRole(ctx, adminID, store.RoleAdmin); err != nil {
		t.Fatalf("SetRole(last admin stays admin): %v", err)
	}
	if err := s.SetRole(ctx, viewer+100, store.RoleAdmin); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SetRole(missing) err = %v, want ErrNotFound", err)
	}
	if err := s.DeleteUser(ctx, viewer+100); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DeleteUser(missing) err = %v, want ErrNotFound", err)
	}

	// With a second admin, the first can step down.
	if err := s.SetRole(ctx, viewer, store.RoleAdmin); err != nil {
		t.Fatalf("SetRole(promote): %v", err)
	}
	if err := s.SetRole(ctx, adminID, store.RoleOperator); err != nil {
		t.Fatalf("SetRole(demote one of two admins): %v", err)
	}
	if u, _ := s.UserByID(ctx, adminID); u.Role != store.RoleOperator {
		t.Fatalf("role after SetRole = %q", u.Role)
	}
	if err := s.DeleteUser(ctx, viewer); !errors.Is(err, store.ErrLastAdmin) {
		t.Fatalf("DeleteUser(new last admin) err = %v, want ErrLastAdmin", err)
	}

	// Removing a user takes their sessions and passkeys with them.
	if err := s.CreateSession(ctx, "op-session", adminID, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := s.DeleteUser(ctx, adminID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if _, err := s.UserByID(ctx, adminID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted user still there: %v", err)
	}
	if _, err := s.SessionUser(ctx, "op-session"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted user's session survived: %v", err)
	}
	if ps, err := s.PasskeysByUser(ctx, adminID); err != nil || len(ps) != 0 {
		t.Fatalf("deleted user's passkeys = %+v, %v", ps, err)
	}
	if n, _ := s.CountUsers(ctx); n != 1 {
		t.Fatalf("CountUsers = %d, want 1", n)
	}
}
