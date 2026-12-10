package api

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/auth"
	"github.com/empus/dockarr/internal/store"
)

// AccountView is an account as the Users panel lists it.
type AccountView struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role" enum:"admin,operator,viewer"`
	Self     bool   `json:"self" doc:"The account making the request"`
}

type usersOutput struct {
	Body struct {
		Users []AccountView `json:"users"`
	}
}

type userIDInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type oneTimePasswordOutput struct {
	Body struct {
		User     AccountView `json:"user"`
		Password string      `json:"password" doc:"A one-time password, shown only now. Its owner changes it after signing in."`
	}
}

// registerUsers adds managing other accounts, for admins. Changing an
// account's role or password signs it out everywhere.
func (s *Server) registerUsers() {
	tags := []string{"users"}

	register(s, admin, huma.Operation{
		OperationID: "list-users", Method: http.MethodGet, Path: "/api/users", Tags: tags,
		Summary: "List the accounts",
	}, func(ctx context.Context, _ *struct{}) (*usersOutput, error) {
		me, _ := userFrom(ctx)
		us, err := s.Store.Users(ctx)
		if err != nil {
			return nil, err
		}
		out := &usersOutput{}
		out.Body.Users = make([]AccountView, len(us))
		for i, u := range us {
			out.Body.Users[i] = accountView(u, me)
		}
		return out, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "create-user", Method: http.MethodPost, Path: "/api/users", Tags: tags,
		Summary: "Add an account with a one-time password", DefaultStatus: http.StatusCreated, Errors: []int{409},
	}, func(ctx context.Context, in *struct {
		Body struct {
			Username string `json:"username" minLength:"3" maxLength:"64" pattern:"^[A-Za-z0-9._-]+$"`
			Role     string `json:"role" enum:"admin,operator,viewer"`
		}
	}) (*oneTimePasswordOutput, error) {
		pw, hash, err := oneTimePassword()
		if err != nil {
			return nil, err
		}
		id, err := s.Store.CreateUser(ctx, in.Body.Username, hash, in.Body.Role)
		if errors.Is(err, store.ErrExists) {
			return nil, huma.Error409Conflict(fmt.Sprintf("there's already an account named %q", in.Body.Username))
		} else if err != nil {
			return nil, err
		}
		out := &oneTimePasswordOutput{}
		out.Body.User = AccountView{ID: id, Username: in.Body.Username, Role: in.Body.Role}
		out.Body.Password = pw
		return out, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "set-user-role", Method: http.MethodPut, Path: "/api/users/{id}/role", Tags: tags,
		Summary: "Change an account's role and sign it out everywhere", DefaultStatus: http.StatusNoContent,
		Errors: []int{404, 409},
	}, func(ctx context.Context, in *struct {
		ID   int64 `path:"id" minimum:"1"`
		Body struct {
			Role string `json:"role" enum:"admin,operator,viewer"`
		}
	}) (*struct{}, error) {
		if err := s.notSelf(ctx, in.ID, "change your own role"); err != nil {
			return nil, err
		}
		if err := usersErr(s.Store.SetRole(ctx, in.ID, in.Body.Role)); err != nil {
			return nil, err
		}
		return nil, s.signOutEverywhere(ctx, in.ID, "role changed")
	})

	register(s, admin, huma.Operation{
		OperationID: "reset-user-password", Method: http.MethodPost, Path: "/api/users/{id}/password", Tags: tags,
		Summary: "Give an account a new one-time password and sign it out everywhere", Errors: []int{404, 409},
	}, func(ctx context.Context, in *userIDInput) (*oneTimePasswordOutput, error) {
		if err := s.notSelf(ctx, in.ID, "reset your own password here; change it in the Password panel"); err != nil {
			return nil, err
		}
		u, err := s.Store.UserByID(ctx, in.ID)
		if err != nil {
			return nil, usersErr(err)
		}
		pw, hash, err := oneTimePassword()
		if err != nil {
			return nil, err
		}
		if err := usersErr(s.Store.SetPassword(ctx, in.ID, hash)); err != nil {
			return nil, err
		}
		if err := s.signOutEverywhere(ctx, in.ID, "password reset"); err != nil {
			return nil, err
		}
		out := &oneTimePasswordOutput{}
		out.Body.User = AccountView{ID: u.ID, Username: u.Username, Role: u.Role}
		out.Body.Password = pw
		return out, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "delete-user", Method: http.MethodDelete, Path: "/api/users/{id}", Tags: tags,
		Summary: "Remove an account with its sessions and passkeys", DefaultStatus: http.StatusNoContent,
		Errors: []int{404, 409},
	}, func(ctx context.Context, in *userIDInput) (*struct{}, error) {
		if err := s.notSelf(ctx, in.ID, "remove yourself"); err != nil {
			return nil, err
		}
		return nil, usersErr(s.Store.DeleteUser(ctx, in.ID))
	})
}

func accountView(u, me store.User) AccountView {
	return AccountView{ID: u.ID, Username: u.Username, Role: u.Role, Self: u.ID == me.ID}
}

// oneTimePassword makes a random password, as `dockarr passwd` does.
func oneTimePassword() (pw, hash string, err error) {
	pw = rand.Text()
	hash, err = auth.HashPassword(pw)
	return pw, hash, err
}

// notSelf refuses an admin doing what to their own account.
func (s *Server) notSelf(ctx context.Context, id int64, what string) error {
	if me, _ := userFrom(ctx); me.ID == id {
		return huma.Error409Conflict("you can't " + what)
	}
	return nil
}

func (s *Server) signOutEverywhere(ctx context.Context, id int64, done string) error {
	if _, err := s.Store.DeleteOtherSessions(ctx, id, ""); err != nil {
		return fmt.Errorf("%s, but signing the account out failed: %w", done, err)
	}
	return nil
}

func usersErr(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return huma.Error404NotFound("there's no such account")
	case errors.Is(err, store.ErrLastAdmin):
		return huma.Error409Conflict("dockarr needs at least one admin: make another account an admin first")
	}
	return err
}
