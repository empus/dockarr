package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/wiring"
)

// Indexers are added to Prowlarr from dockarr. Their credentials pass
// through to Prowlarr and are never stored or returned by dockarr.
func (s *Server) registerIndexers() {
	tags := []string{"indexers"}

	huma.Register(s.api, huma.Operation{
		OperationID: "list-indexers", Method: http.MethodGet, Path: "/api/indexers", Tags: tags,
		Summary: "Prowlarr's indexers", Security: secured, Errors: []int{422, 502},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []wiring.Indexer }, error) {
		list, err := s.Wirer.Indexers(ctx)
		return &struct{ Body []wiring.Indexer }{list}, indexerErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-indexer-definitions", Method: http.MethodGet, Path: "/api/indexers/definitions", Tags: tags,
		Summary: "Private trackers Prowlarr can add", Security: secured, Errors: []int{422, 502},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []wiring.IndexerDef }, error) {
		defs, err := s.Wirer.IndexerDefs(ctx)
		return &struct{ Body []wiring.IndexerDef }{defs}, indexerErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "get-indexer-form", Method: http.MethodGet, Path: "/api/indexers/definitions/{id}", Tags: tags,
		Summary: "The fields a tracker needs", Security: secured, Errors: []int{422, 502},
	}, func(ctx context.Context, in *struct {
		ID string `path:"id" maxLength:"200"`
	}) (*struct{ Body wiring.IndexerForm }, error) {
		f, err := s.Wirer.IndexerForm(ctx, in.ID)
		return &struct{ Body wiring.IndexerForm }{f}, indexerErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "add-indexer", Method: http.MethodPost, Path: "/api/indexers", Tags: tags,
		Summary:     "Add a private tracker to Prowlarr",
		Description: "Prowlarr signs in to test it first; a wrong login or unreachable site is a 422 with Prowlarr's message. Can take up to two minutes.",
		Security:    secured, DefaultStatus: http.StatusCreated, Errors: []int{422, 502},
	}, func(ctx context.Context, in *struct {
		Body struct {
			Definition string         `json:"definition" maxLength:"200"`
			Values     map[string]any `json:"values" doc:"Field name to value, as listed by the definition's form"`
		}
	}) (*struct{ Body wiring.Indexer }, error) {
		ix, err := s.Wirer.AddIndexer(ctx, in.Body.Definition, in.Body.Values)
		return &struct{ Body wiring.Indexer }{ix}, indexerErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "test-indexer", Method: http.MethodPost, Path: "/api/indexers/{id}/test", Tags: tags,
		Summary: "Have Prowlarr test an indexer now", Security: secured,
		DefaultStatus: http.StatusNoContent, Errors: []int{422, 502},
	}, func(ctx context.Context, in *struct {
		ID int `path:"id"`
	}) (*struct{}, error) {
		return &struct{}{}, indexerErr(s.Wirer.TestIndexer(ctx, in.ID))
	})
}

// indexerErr maps problems the user can fix to 422 and Prowlarr failures to 502.
func indexerErr(err error) error {
	var rj *wiring.Rejected
	switch {
	case err == nil:
		return nil
	case errors.As(err, &rj):
		return huma.Error422UnprocessableEntity(rj.Message)
	default:
		return huma.Error502BadGateway("Prowlarr: " + err.Error())
	}
}
