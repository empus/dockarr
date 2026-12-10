package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/chat"
	"github.com/empus/dockarr/internal/irc"
)

// botInput is a bot's settings as the UI sends them. Secrets name only
// what changes: a value sets it, "" clears it, and a missing key keeps it.
type botInput struct {
	Name    string             `json:"name" minLength:"1" maxLength:"50"`
	Enabled bool               `json:"enabled"`
	Config  chat.BotConfig     `json:"config"`
	Secrets map[string]*string `json:"secrets,omitempty" doc:"Changed secrets: sasl, services, clientKey, socks, pass:<host>:<port>, key:<#channel>"`
}

// botSaved is a saved bot and what saving did to the running one.
type botSaved struct {
	Bot     chat.BotView `json:"bot"`
	Outcome string       `json:"outcome" enum:"applied,reconnecting,started,stopped" doc:"How the change reached IRC"`
}

// vpnProxy is whether bots can connect through Gluetun's proxy.
type vpnProxy struct {
	Ready   bool   `json:"ready"`
	Problem string `json:"problem,omitempty" doc:"Why not"`
}

type botID struct {
	ID int64 `path:"id"`
}

// chatErr maps the bot manager's errors to HTTP ones.
func chatErr(err error) error {
	var ie *chat.InputError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, chat.ErrNotFound):
		return huma.Error404NotFound(err.Error())
	case errors.As(err, &ie):
		return huma.Error422UnprocessableEntity(ie.Message)
	}
	return huma.Error502BadGateway(err.Error())
}

func (s *Server) registerChat() {
	tags := []string{"irc"}
	errs := []int{404, 422, 502}

	register(s, viewer, huma.Operation{
		OperationID: "list-chat-commands", Method: http.MethodGet, Path: "/api/chat/commands", Tags: tags,
		Summary: "The bots' commands, with who may use them",
	}, func(context.Context, *struct{}) (*struct{ Body []chat.CommandInfo }, error) {
		return &struct{ Body []chat.CommandInfo }{chat.Commands()}, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "list-chat-presets", Method: http.MethodGet, Path: "/api/chat/presets", Tags: tags,
		Summary: "Known IRC networks, to fill in a new bot",
	}, func(context.Context, *struct{}) (*struct{ Body []chat.Preset }, error) {
		return &struct{ Body []chat.Preset }{chat.Presets()}, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "list-chat-bots", Method: http.MethodGet, Path: "/api/chat/bots", Tags: tags,
		Summary: "Every IRC bot's settings (secrets only say whether they're set)",
	}, func(context.Context, *struct{}) (*struct{ Body []chat.BotView }, error) {
		return &struct{ Body []chat.BotView }{s.Chat.Bots()}, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "create-chat-bot", Method: http.MethodPost, Path: "/api/chat/bots", Tags: tags,
		Summary: "Add an IRC bot", Description: "Needs Seerr, since every bot user is linked to a Seerr user.",
		DefaultStatus: http.StatusCreated, Errors: errs,
	}, func(ctx context.Context, in *struct{ Body botInput }) (*struct{ Body chat.BotView }, error) {
		v, err := s.Chat.Create(ctx, in.Body.Name, in.Body.Enabled, in.Body.Config, in.Body.Secrets)
		return &struct{ Body chat.BotView }{v}, chatErr(err)
	})

	register(s, admin, huma.Operation{
		OperationID: "update-chat-bot", Method: http.MethodPut, Path: "/api/chat/bots/{id}", Tags: tags,
		Summary:     "Save an IRC bot's settings",
		Description: "The running bot takes the change in place where IRC allows, and reconnects where it doesn't.",
		Errors:      errs,
	}, func(ctx context.Context, in *struct {
		ID   int64 `path:"id"`
		Body botInput
	}) (*struct{ Body botSaved }, error) {
		v, outcome, err := s.Chat.Update(ctx, in.ID, in.Body.Name, in.Body.Enabled, in.Body.Config, in.Body.Secrets)
		return &struct{ Body botSaved }{botSaved{v, outcome}}, chatErr(err)
	})

	register(s, admin, huma.Operation{
		OperationID: "delete-chat-bot", Method: http.MethodDelete, Path: "/api/chat/bots/{id}", Tags: tags,
		Summary: "Remove an IRC bot, its users and its log", DefaultStatus: http.StatusNoContent, Errors: errs,
	}, func(ctx context.Context, in *botID) (*struct{}, error) {
		return &struct{}{}, chatErr(s.Chat.Delete(ctx, in.ID))
	})

	register(s, admin, huma.Operation{
		OperationID: "copy-chat-bot", Method: http.MethodPost, Path: "/api/chat/bots/{id}/copy", Tags: tags,
		Summary:       "Copy an IRC bot's settings into a new bot, turned off, without its secrets or users",
		DefaultStatus: http.StatusCreated, Errors: errs,
	}, func(ctx context.Context, in *botID) (*struct{ Body chat.BotView }, error) {
		v, err := s.Chat.Copy(ctx, in.ID)
		return &struct{ Body chat.BotView }{v}, chatErr(err)
	})

	register(s, admin, huma.Operation{
		OperationID: "get-chat-vpn-proxy", Method: http.MethodGet, Path: "/api/chat/vpn-proxy", Tags: tags,
		Summary: "Whether bots can connect through Gluetun's proxy, and if not, why",
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body vpnProxy }, error) {
		out := vpnProxy{Ready: true}
		if err := s.Chat.VPNProxy(ctx); err != nil {
			out = vpnProxy{Problem: err.Error()}
		}
		return &struct{ Body vpnProxy }{out}, nil
	})

	register(s, admin, huma.Operation{
		OperationID: "check-chat-bot", Method: http.MethodPost, Path: "/api/chat/check", Tags: tags,
		Summary:     "Test a bot's connection",
		Description: "Connects to the first server with these settings (and the saved secrets of bot id, if given), logs in, reports what the server offers and quits, joining no channels. Takes up to 40 seconds.",
		Errors:      errs,
	}, func(ctx context.Context, in *struct {
		Body struct {
			ID      int64              `json:"id,omitempty" doc:"The bot whose saved secrets to use; 0 for a new bot"`
			Config  chat.BotConfig     `json:"config"`
			Secrets map[string]*string `json:"secrets,omitempty"`
		}
	}) (*struct{ Body chat.CheckResult }, error) {
		r, err := s.Chat.Check(ctx, in.Body.ID, in.Body.Config, in.Body.Secrets)
		return &struct{ Body chat.CheckResult }{r}, chatErr(err)
	})

	register(s, operator, huma.Operation{
		OperationID: "jump-chat-bot", Method: http.MethodPost, Path: "/api/chat/bots/{id}/jump", Tags: tags,
		Summary: "Reconnect a bot, to its next server or the one named", DefaultStatus: http.StatusNoContent, Errors: errs,
	}, func(_ context.Context, in *struct {
		ID   int64 `path:"id"`
		Body struct {
			Server string `json:"server,omitempty" maxLength:"253" doc:"A configured server's host; empty for the next one"`
		}
	}) (*struct{}, error) {
		return &struct{}{}, chatErr(s.Chat.Jump(in.ID, in.Body.Server))
	})

	register(s, operator, huma.Operation{
		OperationID: "chat-bot-raw-log", Method: http.MethodGet, Path: "/api/chat/bots/{id}/raw", Tags: tags,
		Summary: "The bot's last 500 IRC lines, with secrets hidden", Errors: errs,
	}, func(_ context.Context, in *botID) (*struct{ Body []irc.RawLine }, error) {
		lines, err := s.Chat.RawLog(in.ID)
		return &struct{ Body []irc.RawLine }{lines}, chatErr(err)
	})

	register(s, operator, huma.Operation{
		OperationID: "chat-bot-audit", Method: http.MethodGet, Path: "/api/chat/bots/{id}/audit", Tags: tags,
		Summary: "The newest commands that changed something", Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID    int64 `path:"id"`
		Limit int   `query:"limit" minimum:"1" maximum:"1000" default:"200"`
	}) (*struct{ Body []AuditEntry }, error) {
		rows, err := s.Chat.Audit(ctx, in.ID, in.Limit)
		out := make([]AuditEntry, len(rows))
		for i, r := range rows {
			out[i] = AuditEntry{r.ID, r.Time, r.Who, r.Command, r.Result}
		}
		return &struct{ Body []AuditEntry }{out}, chatErr(err)
	})

	register(s, viewer, huma.Operation{
		OperationID: "chat-status", Method: http.MethodGet, Path: "/api/chat/status", Tags: tags,
		Summary: "Every bot's live state", Description: "The same as /api/stream/chat sends live.",
	}, func(context.Context, *struct{}) (*struct{ Body []chat.BotStatus }, error) {
		return &struct{ Body []chat.BotStatus }{s.Chat.Statuses()}, nil
	})

	s.registerChatUsers(tags, errs)
}

// AuditEntry is a command a bot ran that changed something.
type AuditEntry struct {
	ID      int64     `json:"id"`
	Time    time.Time `json:"time"`
	Who     string    `json:"who" doc:"nick (account)"`
	Command string    `json:"command"`
	Result  string    `json:"result"`
}

// streamChat pushes a "chat" event with every bot's state every couple of
// seconds.
func (s *Server) streamChat(w http.ResponseWriter, r *http.Request) {
	ch := s.Chat.Subscribe(r.Context())
	send := sse(w)
	for {
		select {
		case <-r.Context().Done():
			return
		case st := <-ch:
			if err := send("chat", st); err != nil {
				return
			}
		}
	}
}
