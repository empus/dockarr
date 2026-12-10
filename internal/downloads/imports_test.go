package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/wiring"
)

// A release Sonarr matched only by ID is held for a manual import: dockarr
// lists it, imports the files Sonarr can place into the series it matched,
// skips the rest with the reason, and can reject it instead (blocklist and
// search again, files left in the client).
func TestManualImport(t *testing.T) {
	const blocked, fine = "dddddddddddddddddddddddddddddddddddddddd", "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	var calls []string
	var command map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v3/queue":
			io.WriteString(w, `{"records":[
				{"id":21,"downloadId":"`+strings.ToUpper(blocked)+`","protocol":"torrent","title":"La.Serie.S01E01.1080p","trackedDownloadStatus":"warning","trackedDownloadState":"importBlocked",
				 "statusMessages":[{"title":"x","messages":["Found matching series via grab history, but release was matched to series by ID. Automatic import is not possible."]}],
				 "seriesId":9,"series":{"title":"The Series"},"episode":{"id":90,"seasonNumber":1,"episodeNumber":1,"title":"One"}},
				{"id":22,"downloadId":"`+strings.ToUpper(fine)+`","protocol":"torrent","trackedDownloadState":"downloading","seriesId":9,"series":{"title":"The Series"}}]}`)
		case r.URL.Path == "/api/v3/manualimport":
			calls = append(calls, "GET manualimport "+r.URL.Query().Get("downloadId"))
			io.WriteString(w, `[
				{"path":"/data/torrents/tv/La.Serie/ep1.mkv","relativePath":"ep1.mkv","series":{"id":9},"episodes":[{"id":90}],"quality":{"quality":{"id":3}},"languages":[{"id":1}],"releaseGroup":"GRP","indexerFlags":0,"releaseType":"singleEpisode","rejections":[]},
				{"path":"/data/torrents/tv/La.Serie/sample.mkv","relativePath":"sample.mkv","series":{"id":9},"episodes":[{"id":90}],"rejections":[{"reason":"Sample"}]}]`)
		case r.URL.Path == "/api/v3/command":
			json.NewDecoder(r.Body).Decode(&command)
			calls = append(calls, "POST command")
		case r.URL.Path == "/api/v3/queue/bulk":
			body, _ := io.ReadAll(r.Body)
			calls = append(calls, "DELETE queue "+r.URL.RawQuery+" "+string(body))
		}
	}))
	defer srv.Close()
	h := New(func(_ context.Context, id string) (wiring.Access, error) {
		if id != Sonarr {
			return wiring.Access{}, wiring.ErrDisabled
		}
		return wiring.Access{Base: srv.URL, Key: "k"}, nil
	})
	ctx := context.Background()

	stuck, err := h.Stuck(ctx)
	if err != nil || len(stuck) != 1 || stuck[0].ID != blocked || stuck[0].Title != "The Series S01E01 · One" || stuck[0].Release != "La.Serie.S01E01.1080p" {
		t.Fatalf("Stuck = %+v, %v", stuck, err)
	}
	if _, err := h.Import(ctx, fine); !errors.Is(err, ErrNotBlocked) {
		t.Errorf("importing a download that isn't held: %v", err)
	}
	res, err := h.Import(ctx, blocked)
	if err != nil || res.Imported != 1 || len(res.Skipped) != 1 || res.Skipped[0] != "sample.mkv: Sample" {
		t.Fatalf("Import = %+v, %v", res, err)
	}
	files, _ := command["files"].([]any)
	if command["name"] != "ManualImport" || command["importMode"] != "auto" || len(files) != 1 {
		t.Fatalf("command = %v", command)
	}
	f := files[0].(map[string]any)
	if f["seriesId"] != 9.0 || f["downloadId"] != strings.ToUpper(blocked) || f["path"] != "/data/torrents/tv/La.Serie/ep1.mkv" || f["releaseGroup"] != "GRP" {
		t.Errorf("file = %v", f)
	}
	if err := h.Reject(ctx, blocked); err != nil {
		t.Fatal(err)
	}
	if last := calls[len(calls)-1]; last != `DELETE queue blocklist=true&removeFromClient=false&skipRedownload=false {"ids":[21]}` {
		t.Errorf("reject = %s", last)
	}
	if calls[0] != "GET manualimport "+strings.ToUpper(blocked) {
		t.Errorf("manual import asked for %s", calls[0])
	}
}
