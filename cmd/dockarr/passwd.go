package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/empus/dockarr/internal/auth"
	"github.com/empus/dockarr/internal/config"
	"github.com/empus/dockarr/internal/store"
)

// resetPassword gives an account a new random password, signs it out
// everywhere and prints the password: the way back in when it's lost.
//
//	docker exec dockarr /dockarr passwd admin
func resetPassword(ctx context.Context, cfg config.Config, args []string) (string, error) {
	if len(args) != 1 {
		return "", errors.New("usage: dockarr passwd USERNAME")
	}
	st, err := openStore(ctx, cfg)
	if err != nil {
		return "", err
	}
	defer st.Close()
	u, err := st.UserByUsername(ctx, args[0])
	if errors.Is(err, store.ErrNotFound) {
		return "", fmt.Errorf("there's no account named %q", args[0])
	} else if err != nil {
		return "", err
	}
	pw := rand.Text()
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return "", err
	}
	if err := st.SetPassword(ctx, u.ID, hash); err != nil {
		return "", err
	}
	if _, err := st.DeleteOtherSessions(ctx, u.ID, ""); err != nil {
		return "", fmt.Errorf("password set, but signing out failed: %w", err)
	}
	return pw, nil
}
