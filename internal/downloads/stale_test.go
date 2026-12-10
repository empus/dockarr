package downloads

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/wiring"
)

// A finished download whose folder is gone and whose episodes all have
// files is taken off Sonarr's queue, without touching the client; one with
// an episode still missing, or still downloading, stays.
func TestClearImported(t *testing.T) {
	var deleted []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/queue":
			gone := `"statusMessages":[{"title":"x","messages":["No files found are eligible for import in /data/usenet/tv/X"]}]`
			io.WriteString(w, `{"records":[
				{"id":1,"downloadId":"SABnzbd_nzo_a","protocol":"usenet","status":"completed","title":"Show.S06","trackedDownloadStatus":"warning",`+gone+`,"series":{"title":"Show"},"episode":{"id":61,"seasonNumber":6,"episodeNumber":1,"hasFile":true}},
				{"id":2,"downloadId":"SABnzbd_nzo_a","protocol":"usenet","status":"completed","title":"Show.S06","trackedDownloadStatus":"warning",`+gone+`,"series":{"title":"Show"},"episode":{"id":62,"seasonNumber":6,"episodeNumber":2,"hasFile":true}},
				{"id":3,"downloadId":"SABnzbd_nzo_b","protocol":"usenet","status":"completed","title":"Show.S07","trackedDownloadStatus":"warning",`+gone+`,"series":{"title":"Show"},"episode":{"id":71,"seasonNumber":7,"episodeNumber":1,"hasFile":false}},
				{"id":4,"downloadId":"SABnzbd_nzo_c","protocol":"usenet","status":"downloading","title":"Show.S08","series":{"title":"Show"},"episode":{"id":81,"seasonNumber":8,"episodeNumber":1,"hasFile":true}}]}`)
		case "/api/v3/queue/bulk":
			body, _ := io.ReadAll(r.Body)
			deleted = append(deleted, r.URL.RawQuery+" "+string(body))
		case "/api/v3/history": // what it imported from S07: one episode, twice
			if r.URL.Query().Get("downloadId") == "SABnzbd_nzo_b" && r.URL.Query().Get("eventType") == "3" {
				io.WriteString(w, `{"records":[{"episodeId":71},{"episodeId":71}]}`)
			}
		}
	}))
	defer srv.Close()
	h := New(func(_ context.Context, id string) (wiring.Access, error) {
		if id != Sonarr {
			return wiring.Access{}, wiring.ErrDisabled
		}
		return wiring.Access{Base: srv.URL, Key: "k"}, nil
	})
	done, err := h.ClearImported(context.Background())
	if err != nil || len(done) != 1 || done[0].Release != "Show.S06" {
		t.Fatalf("ClearImported = %+v, %v", done, err)
	}
	want := `blocklist=false&removeFromClient=false&skipRedownload=true {"ids":[1,2]}`
	if len(deleted) != 1 || deleted[0] != want {
		t.Errorf("deleted %q, want %q", deleted, want)
	}

	// S07 is finished but an episode has no file: it stays, says how much was
	// imported, and can be cleared by hand. S08 is still downloading.
	ctx := context.Background()
	a, _ := h.arr(ctx, Sonarr)
	q, _ := a.queue(ctx)
	h.explainPartial(ctx, a, q)
	if m := q["sabnzbd_nzo_b"].media; !m.Clearable || len(m.Messages) != 2 || !strings.HasPrefix(m.Messages[0], "Sonarr imported 1 of its 1 episodes") {
		t.Errorf("S07: %+v", m)
	}
	if err := h.Clear(ctx, "SABnzbd_nzo_c"); !errors.Is(err, ErrNotClearable) {
		t.Errorf("clear a download in progress: %v", err)
	}
	if err := h.Clear(ctx, "SABnzbd_nzo_x"); !errors.Is(err, ErrNotQueued) {
		t.Errorf("clear one not queued: %v", err)
	}
	deleted = nil
	if err := h.Clear(ctx, "sabnzbd_nzo_b"); err != nil || len(deleted) != 1 || deleted[0] != `blocklist=false&removeFromClient=false&skipRedownload=true {"ids":[3]}` {
		t.Errorf("clear S07: %v, %q", err, deleted)
	}
}
