package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/wiring"
)

// fakes runs fake qBittorrent, SABnzbd and Sonarr servers and records the
// calls that change something.
type fakes struct {
	mu      sync.Mutex
	calls   []string
	logins  int
	badPass bool
	srv     map[string]*httptest.Server
}

const (
	hashDL   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hashSeed = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	hashMan  = "cccccccccccccccccccccccccccccccccccccccc"
	hashGone = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee" // its files deleted outside qBittorrent
)

func newFakes(t *testing.T) *fakes {
	f := &fakes{srv: map[string]*httptest.Server{}}
	f.srv[Qbit] = httptest.NewServer(http.HandlerFunc(f.qbit))
	f.srv[Sab] = httptest.NewServer(http.HandlerFunc(f.sab))
	f.srv[Sonarr] = httptest.NewServer(http.HandlerFunc(f.sonarr))
	for _, s := range f.srv {
		t.Cleanup(s.Close)
	}
	return f
}

func (f *fakes) note(r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery+" "+string(body))
}

func (f *fakes) qbit(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/v2/auth/login" {
		f.mu.Lock()
		f.logins++
		f.mu.Unlock()
		r.ParseForm()
		if f.badPass || r.Form.Get("password") != "pw" {
			io.WriteString(w, "Fails.")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: "s1"})
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if c, err := r.Cookie("SID"); err != nil || c.Value != "s1" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	switch r.URL.Path {
	case "/api/v2/torrents/info":
		io.WriteString(w, `[
			{"hash":"`+hashDL+`","name":"Show.S01E02","state":"downloading","size":1000,"completed":250,"progress":0.25,"dlspeed":100,"eta":75,"tracker":"https://tracker.example/announce","added_on":2},
			{"hash":"`+hashSeed+`","name":"Film.2024","state":"stalledUP","size":500,"completed":500,"progress":1,"upspeed":7,"eta":8640000,"added_on":1},
			{"hash":"`+hashMan+`","name":"Manual.Thing","state":"stoppedDL","size":10,"completed":0,"progress":0,"eta":8640000,"added_on":3},
			{"hash":"`+hashGone+`","name":"Gone.Thing","state":"missingFiles","size":10,"completed":0,"progress":0,"eta":8640000,"added_on":4}]`)
	case "/api/v2/torrents/stop":
		w.WriteHeader(http.StatusNotFound) // qBittorrent 4 has no stop
	default:
		f.note(r)
	}
}

func (f *fakes) sab(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("apikey") != "sabkey" {
		io.WriteString(w, `{"error":"API Key Incorrect"}`)
		return
	}
	switch r.URL.Query().Get("mode") {
	case "queue":
		if r.URL.Query().Get("name") != "" {
			f.note(r)
			io.WriteString(w, `{"status":true}`)
			return
		}
		io.WriteString(w, `{"queue":{"paused":false,"kbpersec":"2048.0","slots":[
			{"nzo_id":"SABnzbd_nzo_one","filename":"Film.Two","status":"Downloading","mb":"100.0","mbleft":"25.0","timeleft":"0:01:05","cat":"movies"},
			{"nzo_id":"SABnzbd_nzo_two","filename":"Other","status":"Queued","mb":"50.0","mbleft":"50.0","timeleft":"1:00:00:10","cat":"tv"}]}}`)
	case "history":
		if r.URL.Query().Get("name") == "delete" {
			f.note(r)
			io.WriteString(w, `{"status":true}`)
			return
		}
		io.WriteString(w, `{"history":{"slots":[
			{"nzo_id":"SABnzbd_nzo_old","name":"Old","status":"Completed","bytes":5},
			{"nzo_id":"SABnzbd_nzo_pp","name":"Unpacking","status":"Extracting","bytes":9,"action_line":"Unpacking 1/2"},
			{"nzo_id":"SABnzbd_nzo_bad","name":"Broken","status":"Failed","bytes":9,"fail_message":"Repair failed"}]}}`)
	}
}

func (f *fakes) sonarr(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Api-Key") != "sonarrkey" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch {
	case r.URL.Path == "/api/v3/queue" && r.Method == http.MethodGet:
		io.WriteString(w, `{"records":[
			{"id":11,"downloadId":"`+strings.ToUpper(hashDL)+`","protocol":"torrent","indexer":"Tracker (Prowlarr)","trackedDownloadStatus":"ok","trackedDownloadState":"downloading",
			 "quality":{"quality":{"name":"WEBDL-1080p"}},"seriesId":5,"series":{"title":"Show"},"episode":{"id":40,"seasonNumber":1,"episodeNumber":2,"title":"Two"}},
			{"id":12,"downloadId":"SABnzbd_nzo_pp","protocol":"usenet","trackedDownloadStatus":"warning","trackedDownloadState":"importPending",
			 "statusMessages":[{"title":"x","messages":["Not an upgrade"]}],"series":{"title":"Other"},"episode":{"seasonNumber":3,"episodeNumber":1,"title":"A"}},
			{"id":13,"downloadId":"SABnzbd_nzo_pp","protocol":"usenet","series":{"title":"Other"},"episode":{"seasonNumber":3,"episodeNumber":2,"title":"B"}}]}`)
	case r.URL.Path == "/api/v3/history" && r.URL.Query().Get("eventType") == "1":
		io.WriteString(w, `{"records":[
			{"downloadId":"`+strings.ToUpper(hashSeed)+`","quality":{"quality":{"name":"Bluray-1080p"}},"data":{"indexer":"Tracker"},"seriesId":7,
			 "series":{"title":"Seeded"},"episode":{"id":70,"seasonNumber":2,"episodeNumber":1,"title":"A"}},
			{"downloadId":"`+strings.ToUpper(hashSeed)+`","seriesId":7,"series":{"title":"Seeded"},"episode":{"id":71,"seasonNumber":2,"episodeNumber":2,"title":"B"}},
			{"downloadId":"`+hashDL+`","seriesId":5,"series":{"title":"Old grab"}}]}`)
	default:
		f.note(r)
	}
}

func (f *fakes) hub() *Hub {
	return New(func(_ context.Context, id string) (wiring.Access, error) {
		s, ok := f.srv[id]
		if !ok {
			return wiring.Access{}, wiring.ErrDisabled
		}
		return wiring.Access{Base: s.URL, Key: map[string]string{Sab: "sabkey", Sonarr: "sonarrkey"}[id], User: "u", Password: "pw", VPN: id == Qbit}, nil
	})
}

func TestSnapshotJoinsClientsAndApps(t *testing.T) {
	f := newFakes(t)
	snap := f.hub().Snapshot(context.Background())
	if len(snap.Errors) != 0 {
		t.Fatalf("errors: %v", snap.Errors)
	}
	got := map[string]Download{}
	var order []string
	for _, it := range snap.Items {
		got[it.ID] = it
		order = append(order, it.ID)
	}
	if _, ok := got["SABnzbd_nzo_old"]; ok {
		t.Error("a finished SABnzbd job no app is importing should be left out")
	}
	if order[0] != "SABnzbd_nzo_pp" || order[len(order)-1] != hashSeed {
		t.Errorf("order = %v, want post-processing first and seeding last", order)
	}
	dl := got[hashDL]
	if dl.Media == nil || dl.Media.Title != "Show" || dl.Media.Detail != "S01E02 · Two" || dl.Media.Indexer != "Tracker (Prowlarr)" ||
		dl.Media.ItemID != 5 || dl.Media.EpisodeID != 40 {
		t.Errorf("torrent media = %+v", dl.Media)
	}
	if dl.Tracker != "tracker.example" || dl.ETA != 75 || dl.State != Downloading {
		t.Errorf("torrent = %+v", dl)
	}
	pp := got["SABnzbd_nzo_pp"]
	if pp.State != Processing || pp.Media == nil || pp.Media.Detail != "S03 · 2 episodes" || pp.Media.Messages[0] != "Not an upgrade" ||
		pp.Media.EpisodeID != 0 {
		t.Errorf("post-processing job = %+v %+v", pp, pp.Media)
	}
	// Imported and seeding: named from Sonarr's grabs.
	if m := got[hashSeed].Media; m == nil || m.Title != "Seeded" || m.Detail != "S02 · 2 episodes" || m.ItemID != 7 ||
		m.EpisodeID != 0 || m.Quality != "Bluray-1080p" || m.State != "imported" {
		t.Errorf("seeding media = %+v", m)
	}
	if got[hashMan].Media != nil || got[hashMan].State != Paused {
		t.Errorf("manual torrent = %+v", got[hashMan])
	}
	if one := got["SABnzbd_nzo_one"]; one.Down != 2048*1024 || one.ETA != 65 || one.Progress != 0.75 {
		t.Errorf("SABnzbd job = %+v", one)
	}
	if two := got["SABnzbd_nzo_two"]; two.ETA != 86410 || two.Down != 0 {
		t.Errorf("queued SABnzbd job = %+v", two)
	}
	if len(snap.Clients) != 2 || !snap.Clients[0].VPN || snap.Clients[0].Up != 7 || snap.Clients[1].Down != 2048*1024 {
		t.Errorf("clients = %+v", snap.Clients)
	}
}

func TestAppsNumbersWhenClientUnreadable(t *testing.T) {
	f := newFakes(t)
	f.badPass = true
	snap := f.hub().Snapshot(context.Background())
	if snap.Clients[0].Error == "" {
		t.Fatal("want qBittorrent's login error")
	}
	i := -1
	for n, it := range snap.Items {
		if it.ID == hashDL {
			i = n
		}
	}
	if i < 0 || snap.Items[i].Live || snap.Items[i].Media == nil {
		t.Errorf("want Sonarr's view of the torrent, got %+v", snap.Items)
	}
}

func TestQbitLoginNotRetried(t *testing.T) {
	f := newFakes(t)
	f.badPass = true
	h := f.hub()
	for range 3 {
		h.Snapshot(context.Background())
	}
	if f.logins != 1 {
		t.Errorf("logins = %d, want 1: qBittorrent bans addresses after failed sign-ins", f.logins)
	}
}

func TestRemove(t *testing.T) {
	f := newFakes(t)
	h := f.hub()
	ctx := context.Background()
	if err := h.Remove(ctx, Qbit, hashSeed, false); !errors.Is(err, ErrFinished) {
		t.Errorf("removing a finished torrent: %v, want ErrFinished", err)
	}
	if err := h.Remove(ctx, Sab, "SABnzbd_nzo_pp", false); !errors.Is(err, ErrFinished) {
		t.Errorf("removing a job being unpacked: %v, want ErrFinished", err)
	}
	if err := h.Remove(ctx, Qbit, "dddddddddddddddddddddddddddddddddddddddd", false); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing an unknown torrent: %v", err)
	}
	if err := h.Remove(ctx, Qbit, hashDL, true); err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(ctx, Qbit, hashMan, false); err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(ctx, Sab, "SABnzbd_nzo_one", false); err != nil {
		t.Fatal(err)
	}
	// A failed job's files aren't usable, so it can go even though it finished.
	if err := h.Remove(ctx, Sab, "SABnzbd_nzo_bad", false); err != nil {
		t.Fatal(err)
	}
	// Files qBittorrent lost aren't its any more: only the torrent goes.
	if err := h.Remove(ctx, Qbit, hashGone, false); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`DELETE /api/v3/queue/bulk?blocklist=true&removeFromClient=true&skipRedownload=false {"ids":[11]}`,
		"POST /api/v2/torrents/delete? deleteFiles=true&hashes=" + hashMan,
		"GET /api?apikey=sabkey&del_files=1&mode=queue&name=delete&output=json&value=SABnzbd_nzo_one ",
		"GET /api?apikey=sabkey&del_files=1&mode=history&name=delete&output=json&value=SABnzbd_nzo_bad ",
		"POST /api/v2/torrents/delete? deleteFiles=false&hashes=" + hashGone,
	}
	if strings.Join(f.calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(f.calls, "\n"), strings.Join(want, "\n"))
	}
}

func TestRecheck(t *testing.T) {
	f := newFakes(t)
	h := f.hub()
	ctx := context.Background()
	if err := h.Recheck(ctx, Sab, "SABnzbd_nzo_one"); !errors.Is(err, ErrNotTorrent) {
		t.Errorf("rechecking a SABnzbd job: %v", err)
	}
	if err := h.Recheck(ctx, Qbit, hashGone); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || f.calls[0] != "POST /api/v2/torrents/recheck? hashes="+hashGone {
		t.Errorf("calls = %v", f.calls)
	}
	if it, _ := h.find(ctx, Qbit, hashGone); it.State != Failed || !strings.Contains(it.Message, "can't find its files") {
		t.Errorf("lost torrent = %+v", it)
	}
}

func TestPauseFallsBackToQbit4(t *testing.T) {
	f := newFakes(t)
	if err := f.hub().Pause(context.Background(), Qbit, hashDL, true); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || !strings.HasPrefix(f.calls[0], "POST /api/v2/torrents/pause? hashes="+hashDL) {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestSearch(t *testing.T) {
	f := newFakes(t)
	h := f.hub()
	ctx := context.Background()
	if err := h.Search(ctx, Sonarr, "missing", []int{4, 5}); err != nil {
		t.Fatal(err)
	}
	if err := h.Search(ctx, Sonarr, "cutoff", nil); err != nil {
		t.Fatal(err)
	}
	if err := h.Search(ctx, Radarr, "missing", nil); !errors.Is(err, wiring.ErrDisabled) {
		t.Errorf("Radarr is off: %v", err)
	}
	var cmds []map[string]any
	for _, c := range f.calls {
		var m map[string]any
		json.Unmarshal([]byte(c[strings.Index(c, " {")+1:]), &m)
		cmds = append(cmds, m)
	}
	if len(cmds) != 2 || cmds[0]["name"] != "EpisodeSearch" || len(cmds[0]["episodeIds"].([]any)) != 2 ||
		cmds[1]["name"] != "CutoffUnmetEpisodeSearch" {
		t.Errorf("commands = %v", cmds)
	}
}

func TestTimes(t *testing.T) {
	for in, want := range map[string]int64{"0:02:20": 140, "1:02:03:04": 93784, "": -1, "x": -1} {
		if got := clock(in); got != want {
			t.Errorf("clock(%q) = %d, want %d", in, got, want)
		}
	}
	for in, want := range map[string]int64{"00:02:20": 140, "1.02:03:04": 93784, "": -1} {
		if got := timespan(in); got != want {
			t.Errorf("timespan(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestSubscribeReadsOnlyWhileWatched(t *testing.T) {
	f := newFakes(t)
	h := f.hub()
	h.Interval = time.Millisecond
	ch, stop := h.Subscribe()
	for range 3 {
		if snap := <-ch; len(snap.Items) == 0 {
			t.Fatal("empty snapshot")
		}
	}
	stop()
	h.mu.Lock()
	running := h.stop != nil
	h.mu.Unlock()
	if running {
		t.Error("still reading after the last subscriber left")
	}
}
