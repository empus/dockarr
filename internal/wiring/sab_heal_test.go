package wiring

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// SABnzbd that paused itself for lack of space is resumed once there's
// room, and its download folder moves to the scratch disk once its queue is
// empty.
func TestHealSab(t *testing.T) {
	w, stk, dir := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	misc := map[string]any{"download_dir": "Downloads/incomplete", "download_free": "500M"}
	paused, free, queued := true, "0.40", 3
	warned := time.Now().Add(-time.Hour).Unix()
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		calls = append(calls, q.Get("mode"))
		switch q.Get("mode") {
		case "queue":
			fmt.Fprintf(rw, `{"queue":{"paused":%t,"diskspace1":%q,"noofslots_total":%d}}`, paused, free, queued)
		case "history":
			rw.Write([]byte(`{"history":{"slots":[]}}`))
		case "warnings":
			fmt.Fprintf(rw, `{"warnings":[{"text":"Too little diskspace forcing PAUSE","type":"WARNING","time":%d}]}`, warned)
		case "get_config":
			json.NewEncoder(rw).Encode(map[string]any{"config": map[string]any{"misc": misc}})
		case "resume":
			paused = false
			rw.Write([]byte(`{"status":true}`))
		case "set_config":
			misc[q.Get("keyword")] = q.Get("value")
			rw.Write([]byte(`{"status":true}`))
		}
	}))
	defer srv.Close()
	on := true
	stk.UpdateService(ctx, sabnzbd, &on, map[string]string{"port_8080": port(srv)})
	os.MkdirAll(filepath.Join(dir, "appdata", sabnzbd), 0o755)
	os.WriteFile(filepath.Join(dir, "appdata", sabnzbd, "sabnzbd.ini"), []byte("[misc]\napi_key = sabkey\n"), 0o600)
	r, _ := w.start(ctx, nil)
	var notes []string
	note := func(app, msg string, ok bool) { notes = append(notes, fmt.Sprintf("%t %s", ok, msg)) }

	r.healSab(ctx, note)
	if !paused || len(notes) != 1 || !strings.HasPrefix(notes[0], "false") || !strings.Contains(notes[0], "once 5.5 GB is free") {
		t.Fatalf("still too little space: paused %t, %q", paused, notes)
	}
	free = "30.15"
	r.healSab(ctx, note)
	if paused || len(notes) != 2 || !strings.HasPrefix(notes[1], "true") || !strings.Contains(notes[1], "dockarr resumed it") {
		t.Fatalf("room again: paused %t, %q", paused, notes)
	}
	// Running with jobs queued: the folder stays.
	r.healSab(ctx, note)
	if misc["download_dir"] != "Downloads/incomplete" {
		t.Errorf("moved with %d jobs queued", queued)
	}
	// Paused by hand after it was seen running: left alone.
	paused = true
	r.healSab(ctx, note)
	if !paused || len(notes) != 2 {
		t.Errorf("resumed a pause from before it last ran: %q", notes)
	}
	// Queue empty: the folder moves to the scratch disk.
	paused, queued = false, 0
	r.healed.tried = nil
	r.healSab(ctx, note)
	if misc["download_dir"] != sabIncomplete || len(notes) != 3 || !strings.Contains(notes[2], "now downloads to /scratch/usenet on the scratch disk instead of Downloads/incomplete") {
		t.Errorf("empty queue: %v, %q", misc["download_dir"], notes)
	}
}

func TestSabSize(t *testing.T) {
	for in, want := range map[string]int64{"500M": 500 << 20, "2g": 2 << 30, "1.5K": 1536, "": 0, "100": 100} {
		if got := sabSize(in); got != want {
			t.Errorf("sabSize(%q) = %d, want %d", in, got, want)
		}
	}
}
