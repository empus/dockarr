package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/tautulli"
	"github.com/empus/dockarr/internal/wiring"
)

// RangeInput is a statistics range: the last days days, or start..end, or
// all time (days 0). Days and hours are counted in the tz time zone.
type RangeInput struct {
	Days  int    `query:"days" minimum:"0" maximum:"36500" default:"30" doc:"The last N days including today; 0 for all time"`
	Start string `query:"start" pattern:"^(\\d{4}-\\d{2}-\\d{2})?$" doc:"First day of a custom range, YYYY-MM-DD (overrides days)"`
	End   string `query:"end" pattern:"^(\\d{4}-\\d{2}-\\d{2})?$" doc:"Last day of a custom range (default today)"`
	TZ    string `query:"tz" maxLength:"64" doc:"The viewer's IANA time zone, e.g. Europe/London (default UTC)"`
}

func (in RangeInput) parse() (tautulli.Range, error) {
	r, err := tautulli.ParseRange(in.Days, in.Start, in.End, in.TZ, time.Now())
	if err != nil {
		return r, huma.Error422UnprocessableEntity(err.Error())
	}
	return r, nil
}

// registerStats adds the Statistics page's data, read from Tautulli.
func (s *Server) registerStats() {
	tags := []string{"stats"}
	errs := []int{404, 409, 422, 502}

	huma.Register(s.api, huma.Operation{
		OperationID: "get-stats-summary", Method: http.MethodGet, Path: "/api/stats/summary", Tags: tags,
		Summary:     "Plays and watch time over a range, for charts",
		Description: "Built from Tautulli's history, of everyone or one user. Cached for two minutes.",
		Security:    secured, Errors: errs,
	}, func(ctx context.Context, in *struct {
		RangeInput
		User string `query:"user" pattern:"^\\d*$" doc:"A user's ID; empty for everyone"`
	}) (*struct{ Body tautulli.Summary }, error) {
		r, err := in.parse()
		if err != nil {
			return nil, err
		}
		sum, err := s.tautulli.Summary(ctx, r, in.User)
		return &struct{ Body tautulli.Summary }{sum}, statsErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-stats-users", Method: http.MethodGet, Path: "/api/stats/users", Tags: tags,
		Summary: "Every Plex user Tautulli knows, with all-time totals", Security: secured, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []tautulli.User }, error) {
		users, err := s.tautulli.Users(ctx)
		return &struct{ Body []tautulli.User }{users}, statsErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "get-stats-media", Method: http.MethodGet, Path: "/api/stats/media", Tags: tags,
		Summary: "The libraries and a range's most watched and most popular titles", Security: secured, Errors: errs,
	}, func(ctx context.Context, in *struct {
		RangeInput
		Section string `query:"section" pattern:"^\\d*$" doc:"A library's ID; empty for all"`
	}) (*struct{ Body tautulli.Media }, error) {
		r, err := in.parse()
		if err != nil {
			return nil, err
		}
		m, err := s.tautulli.Media(ctx, r, in.Section)
		return &struct{ Body tautulli.Media }{m}, statsErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-stats-history", Method: http.MethodGet, Path: "/api/stats/history", Tags: tags,
		Summary: "A page of plays, newest first", Security: secured, Errors: errs,
	}, func(ctx context.Context, in *struct {
		RangeInput
		User   string `query:"user" pattern:"^\\d*$" doc:"A user's ID; empty for everyone"`
		Type   string `query:"type" enum:"movie,episode,track,live," doc:"Only this media type"`
		Search string `query:"search" maxLength:"100"`
		Offset int    `query:"offset" minimum:"0" doc:"Rows to skip"`
		Length int    `query:"length" minimum:"1" maximum:"100" default:"25"`
	}) (*struct{ Body tautulli.HistoryPage }, error) {
		r, err := in.parse()
		if err != nil {
			return nil, err
		}
		page, err := s.tautulli.History(ctx, r, tautulli.HistoryQuery{User: in.User, MediaType: in.Type,
			Search: in.Search, Start: in.Offset, Length: in.Length})
		return &struct{ Body tautulli.HistoryPage }{page}, statsErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "get-stats-activity", Method: http.MethodGet, Path: "/api/stats/activity", Tags: tags,
		Summary: "What Plex is streaming now", Security: secured, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body tautulli.Activity }, error) {
		a, err := s.tautulli.Activity(ctx)
		return &struct{ Body tautulli.Activity }{a}, statsErr(err)
	})

	s.mux.Handle("GET /api/stats/image", s.requireUser(s.statsImage))
}

func statsErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, wiring.ErrDisabled):
		return huma.Error404NotFound("Tautulli isn't turned on: turn it on in Settings → Services")
	case errors.Is(err, tautulli.ErrNoKey):
		return huma.Error409Conflict(err.Error())
	}
	return huma.Error502BadGateway(err.Error())
}

// plexImage is a Plex library image path, e.g. /library/metadata/715/thumb/1796576496.
var plexImage = regexp.MustCompile(`^/library/[A-Za-z0-9/_-]+$`)

var imageFallbacks = map[string]bool{"poster": true, "cover": true, "art": true, "user": true}

// statsImage serves a poster, cover or background from Plex through
// Tautulli, so the browser never needs the Plex token.
func (s *Server) statsImage(w http.ResponseWriter, r *http.Request) {
	in := r.URL.Query()
	img := in.Get("img")
	width, werr := strconv.Atoi(in.Get("w"))
	height, herr := strconv.Atoi(in.Get("h"))
	fallback := in.Get("fallback")
	if !plexImage.MatchString(img) || werr != nil || herr != nil || width < 16 || width > 1600 || height < 16 ||
		height > 1600 || (fallback != "" && !imageFallbacks[fallback]) {
		http.Error(w, "img must be a Plex /library/ path, w and h 16 to 1600", http.StatusUnprocessableEntity)
		return
	}
	q := url.Values{"img": {img}, "width": {strconv.Itoa(width)}, "height": {strconv.Itoa(height)}, "img_format": {"jpg"}}
	if fallback != "" {
		q.Set("fallback", fallback)
	}
	data, kind, err := s.tautulli.Image(r.Context(), q)
	if err != nil {
		http.Error(w, "image unavailable", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "private, max-age=86400") // the path changes when the image does
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}
