package downloads

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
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
			gone := `"statusMessages":[{"title":"x","messages":["Import failed, path does not exist or is not accessible by Sonarr: /data/usenet/tv/X"]}]`
			io.WriteString(w, `{"records":[
				{"id":1,"downloadId":"SABnzbd_nzo_a","protocol":"usenet","status":"completed","title":"Show.S06","trackedDownloadStatus":"warning",`+gone+`,"series":{"title":"Show"},"episode":{"id":61,"seasonNumber":6,"episodeNumber":1,"hasFile":true}},
				{"id":2,"downloadId":"SABnzbd_nzo_a","protocol":"usenet","status":"completed","title":"Show.S06","trackedDownloadStatus":"warning",`+gone+`,"series":{"title":"Show"},"episode":{"id":62,"seasonNumber":6,"episodeNumber":2,"hasFile":true}},
				{"id":3,"downloadId":"SABnzbd_nzo_b","protocol":"usenet","status":"completed","title":"Show.S07","trackedDownloadStatus":"warning",`+gone+`,"series":{"title":"Show"},"episode":{"id":71,"seasonNumber":7,"episodeNumber":1,"hasFile":false}},
				{"id":4,"downloadId":"SABnzbd_nzo_c","protocol":"usenet","status":"downloading","title":"Show.S08","series":{"title":"Show"},"episode":{"id":81,"seasonNumber":8,"episodeNumber":1,"hasFile":true}}]}`)
		case "/api/v3/queue/bulk":
			body, _ := io.ReadAll(r.Body)
			deleted = append(deleted, r.URL.RawQuery+" "+string(body))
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
}
