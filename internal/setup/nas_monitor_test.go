package setup

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/nas"
	"github.com/empus/dockarr/internal/stack"
)

func TestNASAlerts(t *testing.T) {
	cfg := nas.Config{Kind: nas.UniFi, URL: "https://nas", APIKey: "k"}
	s := &Service{}
	s.nas.cfg = cfg
	l := nas.Limits{WarnPct: 85, FullPct: 95, DiskTemp: 55}
	cool, hot := 40, 60
	snap := func(temp *int) nas.Reading {
		return nas.Reading{
			Pools: []nas.Pool{{Name: "Pool 1", State: nas.Healthy, Total: 100, Used: 10}},
			Disks: []nas.Disk{{Slot: "1", OK: true, Temp: &cool}, {Slot: "2", OK: true, Temp: temp}},
		}
	}
	read := func(sn nas.Reading, err error) []nasNote { return s.nasRead(cfg, sn, err, l) }
	expect := func(step string, got []nasNote, want ...nasNote) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: notes = %+v, want %+v", step, got, want)
		}
		for i := range want {
			if got[i].Subject != want[i].Subject || got[i].ok != want[i].ok || !strings.HasPrefix(got[i].Message, want[i].Message) {
				t.Errorf("%s: note %d = %+v, want %+v", step, i, got[i], want[i])
			}
		}
	}
	note := func(subject, msg string, ok bool) nasNote {
		return nasNote{nas.Problem{Subject: subject, Message: msg}, ok}
	}

	expect("healthy", read(snap(&cool), nil))
	expect("hot", read(snap(&hot), nil), note("NAS disk 2", "Hotter than 55 °C.", false))
	expect("still hot", read(snap(&hot), nil))
	expect("cool again", read(snap(&cool), nil), note("NAS disk 2", "OK again.", true))
	if st := s.NAS(); st == nil || st.Reading == nil || st.Error != "" || st.ReadAt == nil {
		t.Fatalf("NAS() = %+v", st)
	}

	// Unreadable: told after 5 minutes, once, and when it's back.
	expect("first failure", read(nas.Reading{}, nas.ErrUnavailable))
	if st := s.NAS(); st.Reading == nil || !strings.Contains(st.Error, "starting or updating") {
		t.Fatalf("after a failure NAS() = %+v; the last good reading should stay", st)
	}
	s.nas.failSince = time.Now().Add(-6 * time.Minute)
	expect("5 minutes", read(nas.Reading{}, errors.New("the NAS isn't reachable: timeout")), note(nasSubject, "Can't be read for 5 minutes: The NAS isn't reachable", false))
	expect("still down", read(nas.Reading{}, errors.New("the NAS isn't reachable: timeout")))
	expect("back", read(snap(&cool), nil), note(nasSubject, "Read again.", true))

	// A refused key is told at once and not tried again.
	expect("refused", read(nas.Reading{}, nas.ErrAuth), note(nasSubject, "The NAS refused dockarr's API key", false))
	if !s.nas.refused {
		t.Fatal("a refused key would be tried again")
	}
	// A reading for settings that changed meanwhile is dropped.
	if got := s.nasRead(nas.Config{Kind: nas.UniFi, URL: "https://other", APIKey: "k"}, snap(&hot), nil, l); got != nil {
		t.Fatalf("stale reading: %+v", got)
	}
}

func TestCheckNASAPI(t *testing.T) {
	files := map[string]string{
		"/proxy/drive/api/v2/storage":             "../nas/testdata/unifi/storage.json",
		"/proxy/drive/api/v2/systems/device-info": "../nas/testdata/unifi/device-info.json",
		"/proxy/drive/api/v2/systems/network-io":  "../nas/testdata/unifi/network-io.json",
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		b, _ := os.ReadFile(files[r.URL.Path])
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	}))
	defer srv.Close()
	env := func(kv ...string) *env {
		g := map[string]string{"nas_type": nas.UniFi, "share_warn_pct": "85", "share_full_pct": "95", "nas_disk_temp_max": "55"}
		for i := 0; i < len(kv); i += 2 {
			g[kv[i]] = kv[i+1]
		}
		return &env{cfg: &stack.Config{Global: g}}
	}
	s := &Service{}
	ctx := context.Background()

	if c := s.checkNASAPI(ctx, nil, env("nas_type", nas.None)); len(c) != 1 || c[0].Status != Skip {
		t.Errorf("off: %+v", c)
	}
	c := s.checkNASAPI(ctx, nil, env("nas_url", srv.URL, "nas_api_key", "key", "nas_skip_tls_verify", "true"))
	if len(c) != 2 || c[0].Status != OK || c[0].Detail != `UNAS 2 "UNAS", UniFi OS 6.0.20 · Drive 4.6.4: 1 pool, 2 disks` ||
		c[1].Status != OK || !strings.Contains(c[1].Detail, "hottest disk is at 50 °C") {
		t.Errorf("working: %+v", c)
	}
	c = s.checkNASAPI(ctx, nil, env("nas_url", srv.URL, "nas_api_key", "key", "nas_skip_tls_verify", "true", "nas_disk_temp_max", "45"))
	if c[1].Status != Warn || !strings.Contains(c[1].Detail, "NAS disk 1: Hotter than 45 °C.") {
		t.Errorf("hot disks: %+v", c[1])
	}
	c = s.checkNASAPI(ctx, nil, env("nas_url", srv.URL, "nas_api_key", "key"))
	if c[0].Status != Fail || !strings.Contains(c[0].Detail, "Skip certificate verification") {
		t.Errorf("self-signed: %+v", c[0])
	}
	c = s.checkNASAPI(ctx, nil, env("nas_url", srv.URL, "nas_api_key", "wrong", "nas_skip_tls_verify", "true"))
	if c[0].Status != Fail || !strings.Contains(c[0].Detail, "refused dockarr's API key") {
		t.Errorf("wrong key: %+v", c[0])
	}
}
