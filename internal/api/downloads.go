package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/downloads"
	"github.com/empus/dockarr/internal/wiring"
)

// DownloadRef names one download in its client.
type DownloadRef struct {
	Client string `json:"client" enum:"qbittorrent,sabnzbd"`
	ID     string `json:"id" pattern:"^([0-9A-Fa-f]{40}|[0-9A-Fa-f]{64}|SABnzbd_nzo_[A-Za-z0-9_-]{1,64})$" doc:"The torrent's hash, or SABnzbd's job ID"`
}

// registerDownloads adds the Downloads page: what the clients are doing,
// what Sonarr and Radarr still want, and the few actions on them.
func (s *Server) registerDownloads() {
	tags := []string{"downloads"}
	errs := []int{404, 409, 422, 502}
	type ok struct{ Body struct{} }

	huma.Register(s.api, huma.Operation{
		OperationID: "get-downloads", Method: http.MethodGet, Path: "/api/downloads", Tags: tags,
		Summary:     "Every download in qBittorrent and SABnzbd, labelled by Sonarr and Radarr",
		Description: "The same snapshot /api/stream/downloads sends live.",
		Security:    secured,
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body downloads.Snapshot }, error) {
		return &struct{ Body downloads.Snapshot }{s.Downloads.Snapshot(ctx)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-wanted", Method: http.MethodGet, Path: "/api/downloads/wanted", Tags: tags,
		Summary:  "A page of missing episodes or films, or ones below their quality target",
		Security: secured, Errors: errs,
	}, func(ctx context.Context, in *struct {
		App  string `query:"app" enum:"sonarr,radarr" required:"true"`
		Kind string `query:"kind" enum:"missing,cutoff" default:"missing"`
		Page int    `query:"page" minimum:"1" default:"1"`
		Size int    `query:"size" minimum:"1" maximum:"100" default:"25"`
	}) (*struct{ Body downloads.WantedPage }, error) {
		p, err := s.Downloads.Wanted(ctx, in.App, in.Kind, in.Page, in.Size)
		return &struct{ Body downloads.WantedPage }{p}, downloadsErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-recent-downloads", Method: http.MethodGet, Path: "/api/downloads/recent", Tags: tags,
		Summary: "The latest imports and failed downloads from Sonarr and Radarr", Security: secured, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []downloads.Finished }, error) {
		ev, err := s.Downloads.Recent(ctx, 50)
		return &struct{ Body []downloads.Finished }{ev}, downloadsErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "search-wanted", Method: http.MethodPost, Path: "/api/downloads/search", Tags: tags,
		Summary:     "Ask Sonarr or Radarr to search the indexers",
		Description: "For the given episodes or films, or with none, for everything missing or below its quality target.",
		Security:    secured, Errors: errs,
	}, func(ctx context.Context, in *struct {
		Body struct {
			App  string `json:"app" enum:"sonarr,radarr"`
			Kind string `json:"kind,omitempty" enum:"missing,cutoff" default:"missing"`
			IDs  []int  `json:"ids,omitempty" maxItems:"100" doc:"Episode or film IDs; none for all"`
		}
	}) (*ok, error) {
		return &ok{}, downloadsErr(s.Downloads.Search(ctx, in.Body.App, in.Body.Kind, in.Body.IDs))
	})

	for _, op := range []struct {
		verb  string
		pause bool
	}{{"pause", true}, {"resume", false}} {
		huma.Register(s.api, huma.Operation{
			OperationID: op.verb + "-download", Method: http.MethodPost, Path: "/api/downloads/" + op.verb, Tags: tags,
			Summary: "Pause or resume a download in its client", Security: secured, Errors: errs,
		}, func(ctx context.Context, in *struct{ Body DownloadRef }) (*ok, error) {
			return &ok{}, downloadsErr(s.Downloads.Pause(ctx, in.Body.Client, in.Body.ID, op.pause))
		})
	}

	huma.Register(s.api, huma.Operation{
		OperationID: "remove-download", Method: http.MethodPost, Path: "/api/downloads/remove", Tags: tags,
		Summary: "Remove a download still in progress, and what it has downloaded so far",
		Description: "Through Sonarr or Radarr when one sent it (optionally blocklisting the release so it searches " +
			"for another), else in the client. Finished downloads are refused.",
		Security: secured, Errors: errs,
	}, func(ctx context.Context, in *struct {
		Body struct {
			DownloadRef
			Blocklist bool `json:"blocklist,omitempty" doc:"Don't grab this release again, and search for another"`
		}
	}) (*ok, error) {
		return &ok{}, downloadsErr(s.Downloads.Remove(ctx, in.Body.Client, in.Body.ID, in.Body.Blocklist))
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "import-download", Method: http.MethodPost, Path: "/api/downloads/import", Tags: tags,
		Summary: "Import a download Sonarr or Radarr holds for a manual import",
		Description: "Into the title the app matched it to, as the app's own Manual Import does. Only for a " +
			"download the app holds (trackedDownloadState importBlocked); files it rejects are skipped.",
		Security: secured, Errors: errs,
	}, func(ctx context.Context, in *struct{ Body DownloadRef }) (*struct{ Body downloads.ImportResult }, error) {
		res, err := s.Downloads.Import(ctx, in.Body.ID)
		return &struct{ Body downloads.ImportResult }{res}, downloadsErr(err)
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "reject-download", Method: http.MethodPost, Path: "/api/downloads/reject", Tags: tags,
		Summary: "Reject a release Sonarr or Radarr holds for a manual import",
		Description: "Takes it out of the app's queue, blocklists the release and searches for another. The " +
			"finished files stay in the client.",
		Security: secured, Errors: errs,
	}, func(ctx context.Context, in *struct{ Body DownloadRef }) (*ok, error) {
		return &ok{}, downloadsErr(s.Downloads.Reject(ctx, in.Body.ID))
	})
}

func downloadsErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, wiring.ErrDisabled):
		return huma.Error404NotFound("that app isn't turned on: turn it on in Settings → Services")
	case errors.Is(err, downloads.ErrNotFound):
		return huma.Error404NotFound(err.Error())
	case errors.Is(err, downloads.ErrFinished), errors.Is(err, downloads.ErrNotBlocked):
		return huma.Error409Conflict(err.Error())
	}
	return huma.Error502BadGateway(err.Error())
}

// streamDownloads pushes a "downloads" event with every snapshot, about
// every two seconds, which also keeps proxies from closing it. The clients are read only while someone is watching.
func (s *Server) streamDownloads(w http.ResponseWriter, r *http.Request) {
	ch, cancel := s.Downloads.Subscribe()
	defer cancel()
	send := sse(w)
	for {
		select {
		case <-r.Context().Done():
			return
		case snap := <-ch:
			if err := send("downloads", snap); err != nil {
				return
			}
		}
	}
}
