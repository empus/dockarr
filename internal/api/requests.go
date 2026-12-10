package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/requests"
	"github.com/empus/dockarr/internal/wiring"
)

// registerRequests adds the Requests page: Seerr's requests, to approve or
// decline from a phone, and failed ones to retry or remove.
func (s *Server) registerRequests() {
	tags := []string{"requests"}
	errs := []int{404, 409, 502}

	register(s, viewer, huma.Operation{
		OperationID: "list-requests", Method: http.MethodGet, Path: "/api/requests", Tags: tags,
		Summary: "A page of Seerr's requests, newest first", Errors: errs,
	}, func(ctx context.Context, in *struct {
		Filter string `query:"filter" enum:"pending,all,processing,available,failed" default:"pending"`
		Page   int    `query:"page" minimum:"1" maximum:"10000" default:"1"`
	}) (*struct{ Body requests.Page }, error) {
		p, err := s.Requests.List(ctx, in.Filter, in.Page)
		return &struct{ Body requests.Page }{p}, requestsErr(err)
	})

	for _, op := range []struct {
		verb    string
		approve bool
	}{{"approve", true}, {"decline", false}} {
		register(s, operator, huma.Operation{
			OperationID: op.verb + "-request", Method: http.MethodPost, Path: "/api/requests/{id}/" + op.verb, Tags: tags,
			Summary: "Approve or decline a pending request", Errors: errs,
		}, func(ctx context.Context, in *struct {
			ID int `path:"id" minimum:"1"`
		}) (*struct{ Body struct{} }, error) {
			return &struct{ Body struct{} }{}, requestsErr(s.Requests.Decide(ctx, in.ID, op.approve))
		})
	}

	register(s, operator, huma.Operation{
		OperationID: "retry-request", Method: http.MethodPost, Path: "/api/requests/{id}/retry", Tags: tags,
		Summary: "Send a failed request to Sonarr or Radarr again", Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID int `path:"id" minimum:"1"`
	}) (*struct{ Body struct{} }, error) {
		return &struct{ Body struct{} }{}, requestsErr(s.Requests.Retry(ctx, in.ID))
	})

	register(s, operator, huma.Operation{
		OperationID: "delete-request", Method: http.MethodDelete, Path: "/api/requests/{id}", Tags: tags,
		Summary:     "Remove a request from Seerr",
		Description: "What it already downloaded stays; the person can ask for it again.", Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID int `path:"id" minimum:"1"`
	}) (*struct{ Body struct{} }, error) {
		return &struct{ Body struct{} }{}, requestsErr(s.Requests.Delete(ctx, in.ID))
	})
}

func requestsErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, wiring.ErrDisabled):
		return huma.Error404NotFound("Seerr isn't turned on: turn it on in Settings → Services")
	case errors.Is(err, requests.ErrNotPending), errors.Is(err, requests.ErrNoRequest):
		return huma.Error409Conflict(err.Error())
	}
	return huma.Error502BadGateway(err.Error())
}
