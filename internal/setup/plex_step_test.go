package setup

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakePlexTV is plex.tv: a PIN approved on the second look, one account with
// one server.
func fakePlexTV(t *testing.T) *httptest.Server {
	looks := 0
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Client-Identifier") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reply := func(v any) { json.NewEncoder(w).Encode(v) }
		authed := r.Header.Get("X-Plex-Token") == "plextok"
		switch {
		case r.URL.Path == "/api/v2/pins/42":
			looks++
			pin := map[string]any{"id": 42, "code": "abc", "expiresAt": time.Now().Add(time.Hour)}
			if looks > 1 {
				pin["authToken"] = "plextok"
			}
			reply(pin)
		case r.URL.Path == "/api/v2/user" && authed:
			reply(map[string]string{"username": "mike"})
		case r.URL.Path == "/api/v2/resources" && authed:
			reply([]map[string]any{
				{"name": "NAS", "clientIdentifier": "srv1", "owned": true, "provides": "server", "presence": true, "connections": []map[string]any{
					{"protocol": "https", "address": "203.0.113.9", "port": 32400, "local": false},
					{"protocol": "http", "address": "192.168.1.10", "port": 32400, "local": true},
				}},
				{"name": "Friend", "clientIdentifier": "srv2", "owned": false, "provides": "server"},
			})
		case r.URL.Path == "/api/claim/token.json" && authed:
			reply(map[string]string{"token": "claim-x"})
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
}

func TestPlexStep(t *testing.T) {
	d := &fakeDocker{
		shell: func(string) (string, error) { return "192.168.1.50\n", nil },
		other: func(args []string) (string, error) {
			if args[0] == "inspect" {
				return "running", nil
			}
			return "", errors.New("no such folder") // the share's folders keep their configured names
		},
	}
	s := newService(t, d)
	tv := fakePlexTV(t)
	defer tv.Close()
	s.PlexTV, s.PlexClients = tv.URL, tv.URL
	s.http.Timeout = 200 * time.Millisecond // nothing answers at the server's LAN address here
	ctx := context.Background()

	if err := run(t, s, "plex", "signin", Input{Pin: 42}); err != nil {
		t.Fatal(err)
	}
	if e, _ := s.env(ctx); s.choosePlex(ctx, io.Discard, e, Input{Plex: "srv1"}) != nil {
		t.Fatal("couldn't choose srv1")
	}
	st, _ := s.Plex(ctx)
	if !st.SignedIn || st.User != "mike" || len(st.Servers) != 1 || st.Servers[0].Address != "192.168.1.10" || st.Choice != "srv1" {
		t.Fatalf("state = %+v", st)
	}
	if c := checks(t, s, "plex"); c["account"].Status != OK || c["server"].Status != Fail {
		t.Errorf("checks = %+v", c)
	}

	// A new server in the stack: claimed for the account, given its LAN
	// address and a TV and a Movies library.
	if e, _ := s.env(ctx); s.choosePlex(ctx, io.Discard, e, Input{Plex: inStack}) != nil {
		t.Fatal("couldn't choose the stack")
	}
	var prefs, added []string
	claimed := func() bool { // once started with the claim token
		cfg, _ := s.stack.Config(ctx)
		return cfg.Services["plex"].Values["claim_token"] != ""
	}
	pms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/identity":
			json.NewEncoder(w).Encode(map[string]any{"MediaContainer": map[string]any{"claimed": claimed(), "version": "1.43", "machineIdentifier": "srv1"}})
		case "/library/sections":
			if r.Method == http.MethodPost {
				added = append(added, r.URL.Query().Get("type")+" "+r.URL.Query().Get("location"))
			}
			io.WriteString(w, `{"MediaContainer":{"Directory":[]}}`)
		case "/:/prefs":
			prefs = append(prefs, r.URL.RawQuery)
		}
	}))
	defer pms.Close()
	host, port, _ := strings.Cut(strings.TrimPrefix(pms.URL, "http://"), ":")
	s.stack.UpdateGlobal(ctx, map[string]string{"plex_host": host, "plex_port": port})
	e, _ := s.env(ctx)
	if !plexInStack(e) {
		t.Fatal("choosing the stack didn't turn Plex on")
	}
	if err := s.startPlex(ctx, io.Discard, e); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := s.stack.Config(ctx); cfg.Services["plex"].Values["claim_token"] != "claim-x" {
		t.Error("no claim token for the first start")
	}
	if strings.Join(added, ",") != "show /data/tv,movie /data/movies" || len(prefs) != 1 || !strings.Contains(prefs[0], "customConnections") {
		t.Errorf("libraries %q, prefs %q", added, prefs)
	}
	// The stack's server is the stack choice, not one of "your servers".
	if st, _ := s.Plex(ctx); len(st.Servers) != 0 || st.Choice != inStack {
		t.Errorf("state = %+v", st)
	}
}

// Steps for services that are off are skipped and don't hold up finishing.
func TestSkippedSteps(t *testing.T) {
	s := newService(t, &fakeDocker{})
	steps, _, _ := s.Steps(context.Background())
	skipped := map[string]bool{}
	for _, st := range steps {
		skipped[st.ID] = st.Skipped
	}
	if !skipped["usenet"] || !skipped["domain"] || skipped["plex"] || skipped["vpn"] || skipped["apps"] {
		t.Errorf("skipped = %v", skipped)
	}
}
