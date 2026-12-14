package wiring

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// A web app that answered and then stops for three checks is restarted; if
// that doesn't help it's reported once, and again when it answers. One that
// never answered is left alone.
func TestWatchAnswers(t *testing.T) {
	d := &recDocker{}
	w, stk, _ := newTestWirer(t, d)
	ctx := context.Background()
	var up atomic.Bool
	up.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			hj, _ := rw.(http.Hijacker)
			c, _, _ := hj.Hijack()
			c.Close()
		}
	}))
	defer srv.Close()
	on := true
	stk.UpdateService(ctx, "sonarr", &on, map[string]string{"port_8989": port(srv)})
	var notes []string
	note := func(app, msg string, ok bool) { notes = append(notes, fmt.Sprintf("%t %s: %s", ok, app, msg)) }
	check := func() {
		w.healed.mu.Lock()
		delete(w.healed.tried, "answers")
		w.healed.mu.Unlock()
		w.WatchAnswers(ctx, note)
	}
	restarts := func() int {
		return len(slices.DeleteFunc(slices.Clone(d.runs), func(r string) bool { return !strings.HasPrefix(r, "restart ") }))
	}

	check() // answers
	up.Store(false)
	check()
	check()
	if len(notes) != 0 || restarts() != 0 {
		t.Fatalf("acted before 15 minutes: %q", notes)
	}
	check()
	if restarts() != 1 || len(notes) != 1 || !strings.HasPrefix(notes[0], "true Sonarr: Was running but hadn't answered for 15 minutes") {
		t.Fatalf("restart: %q, runs %q", notes, d.runs)
	}
	check()
	check()
	check()
	check()
	if restarts() != 1 || len(notes) != 2 || !strings.HasPrefix(notes[1], "false Sonarr: Running, but not answering") {
		t.Fatalf("still silent: %q", notes)
	}
	up.Store(true)
	check()
	if len(notes) != 3 || notes[2] != "true Sonarr: Answering again." {
		t.Errorf("back: %q", notes)
	}
}

// An app behind a VPN that's down or unhealthy isn't checked: it can't
// answer, and restarting it wouldn't help.
func TestNetUp(t *testing.T) {
	d := &recDocker{}
	w, stk, _ := newTestWirer(t, d)
	ctx := context.Background()
	r, err := w.start(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	vpn := stk.Container("gluetun")
	for status, want := range map[string]bool{
		"running healthy":   true,
		"running":           true,
		"running unhealthy": false,
		"running starting":  false,
		"exited":            false,
	} {
		d.status = map[string]string{vpn: status}
		if got := r.netUp(ctx, "gluetun"); got != want {
			t.Errorf("%q: up %t, want %t", status, got, want)
		}
	}
	if !r.netUp(ctx, "") {
		t.Error("an app on its own network counts as down")
	}
}
