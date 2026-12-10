package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/auth"
	"github.com/empus/dockarr/internal/store"
)

// PasskeyInfo is the public view of a registered passkey.
type PasskeyInfo struct {
	ID         string     `json:"id" doc:"Credential ID (base64url)"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

type optionsOutput struct {
	Body struct {
		Options json.RawMessage `json:"options" doc:"WebAuthn options JSON for PublicKeyCredential.parse*OptionsFromJSON"`
	}
}

type passkeyLoginInput struct {
	Body struct {
		Credential json.RawMessage `json:"credential" doc:"PublicKeyCredential.toJSON() from the browser"`
	}
}

type passkeyCreateInput struct {
	Body struct {
		Name       string          `json:"name" minLength:"1" maxLength:"64"`
		Credential json.RawMessage `json:"credential" doc:"PublicKeyCredential.toJSON() from the browser"`
	}
}

type passkeyListOutput struct {
	Body struct {
		Items []PasskeyInfo `json:"items"`
	}
}

type passkeyOutput struct {
	Body PasskeyInfo
}

var b64 = base64.RawURLEncoding

func (s *Server) registerPasskeys() {
	tags := []string{"passkeys"}
	disabled := huma.Error503ServiceUnavailable("passkeys need dockarr to be reached at the HTTPS address set in DOCKARR_URL")

	huma.Register(s.api, huma.Operation{
		OperationID: "passkey-login-begin", Method: http.MethodPost, Path: "/api/auth/passkey/begin", Tags: tags,
		Summary: "Start a passkey sign-in", Errors: []int{429, 503},
	}, func(ctx context.Context, _ *struct{}) (*optionsOutput, error) {
		if s.Passkeys == nil {
			return nil, disabled
		}
		if !s.starts.Attempt(s.clientIP(ctx)) {
			return nil, huma.Error429TooManyRequests("too many passkey sign-ins started, try again in a minute")
		}
		opts, err := s.Passkeys.BeginLogin()
		return options(opts, err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "passkey-login-finish", Method: http.MethodPost, Path: "/api/auth/passkey/finish", Tags: tags,
		Summary: "Finish a passkey sign-in", Errors: []int{401, 429, 503},
	}, func(ctx context.Context, in *passkeyLoginInput) (*sessionOutput, error) {
		if s.Passkeys == nil {
			return nil, disabled
		}
		ip := s.clientIP(ctx)
		if !s.limiter.Attempt(ip) {
			return nil, huma.Error429TooManyRequests("too many failed attempts, try again later")
		}
		var user store.User
		cred, err := s.Passkeys.FinishLogin(in.Body.Credential, func(id int64) (auth.Account, error) {
			var err error
			if user, err = s.Store.UserByID(ctx, id); err != nil {
				return auth.Account{}, err
			}
			return s.account(ctx, user)
		})
		if err != nil {
			return nil, huma.Error401Unauthorized("passkey sign-in failed", err)
		}
		if err := s.Store.TouchPasskey(ctx, cred.ID, cred.Record, time.Now()); err != nil {
			return nil, err
		}
		s.limiter.Reset(ip)
		return s.startSession(ctx, user)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-passkeys", Method: http.MethodGet, Path: "/api/passkeys", Tags: tags,
		Summary: "List your passkeys", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*passkeyListOutput, error) {
		u, _ := userFrom(ctx)
		ps, err := s.Store.PasskeysByUser(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		out := &passkeyListOutput{}
		out.Body.Items = make([]PasskeyInfo, len(ps))
		for i, p := range ps {
			out.Body.Items[i] = passkeyInfo(p)
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "passkey-register-begin", Method: http.MethodPost, Path: "/api/passkeys/begin", Tags: tags,
		Summary: "Start adding a passkey", Security: secured, Errors: []int{503},
	}, func(ctx context.Context, _ *struct{}) (*optionsOutput, error) {
		if s.Passkeys == nil {
			return nil, disabled
		}
		u, _ := userFrom(ctx)
		acct, err := s.account(ctx, u)
		if err != nil {
			return nil, err
		}
		return options(s.Passkeys.BeginRegistration(acct))
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "create-passkey", Method: http.MethodPost, Path: "/api/passkeys", Tags: tags,
		Summary: "Finish adding a passkey", Security: secured, DefaultStatus: http.StatusCreated, Errors: []int{400, 503},
	}, func(ctx context.Context, in *passkeyCreateInput) (*passkeyOutput, error) {
		if s.Passkeys == nil {
			return nil, disabled
		}
		u, _ := userFrom(ctx)
		acct, err := s.account(ctx, u)
		if err != nil {
			return nil, err
		}
		cred, err := s.Passkeys.FinishRegistration(acct, in.Body.Credential)
		if err != nil {
			return nil, huma.Error400BadRequest("passkey could not be verified", err)
		}
		p := store.Passkey{ID: cred.ID, UserID: u.ID, Name: in.Body.Name, Credential: cred.Record, CreatedAt: time.Now()}
		if err := s.Store.CreatePasskey(ctx, p); err != nil {
			return nil, err
		}
		return &passkeyOutput{Body: passkeyInfo(p)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "delete-passkey", Method: http.MethodDelete, Path: "/api/passkeys/{id}", Tags: tags,
		Summary: "Remove a passkey", Security: secured, DefaultStatus: http.StatusNoContent, Errors: []int{404},
	}, func(ctx context.Context, in *struct {
		ID string `path:"id" doc:"Credential ID (base64url)"`
	}) (*struct{}, error) {
		u, _ := userFrom(ctx)
		id, err := b64.DecodeString(in.ID)
		if err != nil {
			return nil, huma.Error404NotFound("passkey not found")
		}
		switch err := s.Store.DeletePasskey(ctx, u.ID, id); {
		case errors.Is(err, store.ErrNotFound):
			return nil, huma.Error404NotFound("passkey not found")
		case err != nil:
			return nil, err
		}
		return &struct{}{}, nil
	})
}

// account loads u's passkeys into the form the auth package needs.
func (s *Server) account(ctx context.Context, u store.User) (auth.Account, error) {
	ps, err := s.Store.PasskeysByUser(ctx, u.ID)
	if err != nil {
		return auth.Account{}, err
	}
	records := make([][]byte, len(ps))
	for i, p := range ps {
		records[i] = p.Credential
	}
	return auth.NewAccount(u.ID, u.Username, records)
}

func options(opts json.RawMessage, err error) (*optionsOutput, error) {
	if err != nil {
		return nil, err
	}
	out := &optionsOutput{}
	out.Body.Options = opts
	return out, nil
}

func passkeyInfo(p store.Passkey) PasskeyInfo {
	info := PasskeyInfo{ID: b64.EncodeToString(p.ID), Name: p.Name, CreatedAt: p.CreatedAt}
	if !p.LastUsedAt.IsZero() {
		info.LastUsedAt = &p.LastUsedAt
	}
	return info
}
