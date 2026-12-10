package main

import (
	"context"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/auth"
	"github.com/empus/dockarr/internal/config"
	"github.com/empus/dockarr/internal/store/sqlite"
)

func TestResetPassword(t *testing.T) {
	ctx := context.Background()
	cfg := config.Config{ConfigDir: t.TempDir()}
	st, err := sqlite.Open(ctx, cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.CreateFirstAdmin(ctx, "admin", "old")
	if err == nil {
		err = st.CreateSession(ctx, "tok", id, time.Now().Add(time.Hour))
	}
	if err == nil {
		_, err = st.CreateUser(ctx, "viewer", "old", "viewer")
	}
	st.Close()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := resetPassword(ctx, cfg, []string{"nobody"}); err == nil {
		t.Error("reset an account that doesn't exist")
	}
	if _, err := resetPassword(ctx, cfg, []string{"viewer"}); err != nil {
		t.Errorf("reset a viewer: %v", err)
	}
	pw, err := resetPassword(ctx, cfg, []string{"Admin"})
	if err != nil || len(pw) < 16 {
		t.Fatalf("reset = %q, %v", pw, err)
	}
	st, _ = sqlite.Open(ctx, cfg.DBPath())
	defer st.Close()
	u, _ := st.UserByID(ctx, id)
	if ok, _ := auth.VerifyPassword(pw, u.PasswordHash); !ok {
		t.Error("the printed password doesn't work")
	}
	if _, err := st.SessionUser(ctx, "tok"); err == nil {
		t.Error("an old session survived the reset")
	}
}
