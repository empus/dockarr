package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/chat"
	"github.com/empus/dockarr/internal/requests"
)

// chatUserInput is a bot user as the UI sends it.
type chatUserInput struct {
	Handle string `json:"handle" minLength:"1" maxLength:"32" doc:"A name for them in dockarr and in the bot's commands"`
	chat.UserData
}

func (s *Server) registerChatUsers(tags []string, errs []int) {
	register(s, admin, huma.Operation{
		OperationID: "list-chat-seerr-users", Method: http.MethodGet, Path: "/api/chat/seerr-users", Tags: tags,
		Summary: "Seerr's users, to link bot users to", Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []requests.SeerrUser }, error) {
		u, err := s.Chat.SeerrUsers(ctx)
		return &struct{ Body []requests.SeerrUser }{u}, chatErr(err)
	})

	register(s, admin, huma.Operation{
		OperationID: "list-chat-users", Method: http.MethodGet, Path: "/api/chat/bots/{id}/users", Tags: tags,
		Summary: "A bot's users", Errors: errs,
	}, func(ctx context.Context, in *botID) (*struct{ Body []chat.UserView }, error) {
		u, err := s.Chat.Users(ctx, in.ID)
		return &struct{ Body []chat.UserView }{u}, chatErr(err)
	})

	register(s, admin, huma.Operation{
		OperationID: "create-chat-user", Method: http.MethodPost, Path: "/api/chat/bots/{id}/users", Tags: tags,
		Summary: "Add a bot user", Description: "Every user is linked to a Seerr user, who their requests are made as.",
		DefaultStatus: http.StatusCreated, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID   int64 `path:"id"`
		Body chatUserInput
	}) (*struct{ Body chat.BotUser }, error) {
		u, err := s.Chat.CreateUser(ctx, in.ID, in.Body.Handle, in.Body.UserData)
		return &struct{ Body chat.BotUser }{u}, chatErr(err)
	})

	register(s, admin, huma.Operation{
		OperationID: "update-chat-user", Method: http.MethodPut, Path: "/api/chat/bots/{id}/users/{user}", Tags: tags,
		Summary: "Change a bot user", Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID   int64 `path:"id"`
		User int64 `path:"user"`
		Body chatUserInput
	}) (*struct{ Body chat.BotUser }, error) {
		u, err := s.Chat.UpdateUser(ctx, in.ID, in.User, in.Body.Handle, in.Body.UserData)
		return &struct{ Body chat.BotUser }{u}, chatErr(err)
	})

	register(s, admin, huma.Operation{
		OperationID: "delete-chat-user", Method: http.MethodDelete, Path: "/api/chat/bots/{id}/users/{user}", Tags: tags,
		Summary: "Remove a bot user", DefaultStatus: http.StatusNoContent, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID   int64 `path:"id"`
		User int64 `path:"user"`
	}) (*struct{}, error) {
		return &struct{}{}, chatErr(s.Chat.DeleteUser(ctx, in.ID, in.User))
	})
}
