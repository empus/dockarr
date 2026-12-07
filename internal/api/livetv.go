package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/wiring"
)

// Live TV: IPTV sources are added to Dispatcharr from dockarr, and their
// logins pass straight through to it; dockarr never stores or returns them.
// MediaMTX's streams are listed with what OBS needs to send them, except the
// streaming password, which dockarr never shows.
func (s *Server) registerLiveTV() {
	tags := []string{"livetv"}

	huma.Register(s.api, huma.Operation{
		OperationID: "get-live-streams", Method: http.MethodGet, Path: "/api/livetv/streams", Tags: tags,
		Summary: "MediaMTX's streams, which are live, and where OBS sends them", Security: secured, Errors: []int{422},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body wiring.StreamSetup }, error) {
		st, err := s.Wirer.Streams(ctx)
		return &struct{ Body wiring.StreamSetup }{st}, liveErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-iptv-sources", Method: http.MethodGet, Path: "/api/livetv/sources", Tags: tags,
		Summary: "Dispatcharr's IPTV playlists and guides, without their addresses or logins", Security: secured, Errors: []int{422, 502},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []wiring.IPTVSource }, error) {
		list, err := s.Wirer.IPTVSources(ctx)
		return &struct{ Body []wiring.IPTVSource }{list}, liveErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "add-iptv-source", Method: http.MethodPost, Path: "/api/livetv/sources", Tags: tags,
		Summary:     "Add an M3U playlist, Xtream Codes login or XMLTV guide to Dispatcharr",
		Description: "Dispatcharr fetches it straight away. The login goes to Dispatcharr and isn't stored by dockarr.",
		Security:    secured, DefaultStatus: http.StatusCreated, Errors: []int{422, 502},
	}, func(ctx context.Context, in *struct{ Body wiring.NewIPTVSource }) (*struct{ Body wiring.IPTVSource }, error) {
		src, err := s.Wirer.AddIPTVSource(ctx, in.Body)
		return &struct{ Body wiring.IPTVSource }{src}, liveErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "remove-iptv-source", Method: http.MethodDelete, Path: "/api/livetv/sources/{kind}/{id}", Tags: tags,
		Summary: "Remove a playlist (and the channels Dispatcharr made from it) or a guide from Dispatcharr", Security: secured,
		DefaultStatus: http.StatusNoContent, Errors: []int{422, 502},
	}, func(ctx context.Context, in *struct {
		Kind string `path:"kind" enum:"m3u,xtream,epg"`
		ID   int    `path:"id"`
	}) (*struct{}, error) {
		return &struct{}{}, liveErr(s.Wirer.RemoveIPTVSource(ctx, in.Kind, in.ID))
	})
}

// liveErr maps problems the user can fix to 422 and app failures to 502.
func liveErr(err error) error { return appErr(err, "") }
