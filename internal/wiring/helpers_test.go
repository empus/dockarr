package wiring

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/plex"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store/sqlite"
)

func TestPlexMap(t *testing.T) {
	sec := func(kind string, paths ...string) plex.Section {
		s := plex.Section{Type: kind}
		for _, p := range paths {
			s.Locations = append(s.Locations, struct {
				Path string `json:"path"`
			}{p})
		}
		return s
	}
	for _, c := range []struct {
		secs     []plex.Section
		from, to string
	}{
		{[]plex.Section{sec("show", "/data/TV")}, "", ""},                                                         // same path: no mapping
		{[]plex.Section{sec("show", "/volume1/media/tv"), sec("movie", "/m")}, "/data/TV/", "/volume1/media/tv/"}, // same folder name
		{[]plex.Section{sec("show", "/srv/Shows")}, "/data/TV/", "/srv/Shows/"},                                   // the only TV library
		{[]plex.Section{sec("show", "/a/Shows", "/b/Kids")}, "", ""},                                              // can't tell which
	} {
		if from, to := plexMap(c.secs, "show", "/data/TV"); from != c.from || to != c.to {
			t.Errorf("%+v: got %q → %q, want %q → %q", c.secs, from, to, c.from, c.to)
		}
	}
}

// recDocker reports every container running and records what it's asked.
type recDocker struct {
	mu   sync.Mutex
	runs []string
}

func (d *recDocker) Run(_ context.Context, _ io.Writer, args ...string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.runs = append(d.runs, strings.Join(args, " "))
	if args[0] == "inspect" {
		return "running\n", nil
	}
	return "", nil
}

func newTestWirer(t *testing.T, d *recDocker) (*Wirer, *stack.Manager, string) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	cat, _ := catalog.Load()
	st, err := sqlite.Open(ctx, filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	box, _ := secrets.Open(filepath.Join(dir, "secret.key"))
	stk := stack.NewManager(st, box, cat, stack.Paths{Dir: dir, AppData: filepath.Join(dir, "appdata")}, noRunner{})
	stk.UpdateGlobal(ctx, map[string]string{"app_password": "pw", "plex_token": "plextok", "plex_host": "192.168.1.5"})
	w := New(stk, d)
	w.HostAddr, w.Wait, w.Ready = "127.0.0.1", time.Millisecond, time.Second
	return w, stk, dir
}

func port(srv *httptest.Server) string { return srv.URL[strings.LastIndex(srv.URL, ":")+1:] }

// qbit_manage gets a config with only tagging on, written once per change.
func TestQbitManageConfig(t *testing.T) {
	d := &recDocker{}
	w, _, dir := newTestWirer(t, d)
	os.MkdirAll(filepath.Join(dir, "appdata", "qbit_manage"), 0o755)
	ctx := context.Background()
	r, _ := w.start(ctx, func(_ context.Context, rel string) string { return strings.ToUpper(rel[:1]) + rel[1:] })
	var out bytes.Buffer
	for range 2 {
		if err := r.wireQbitManage(ctx, &out); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "appdata", "qbit_manage", "config.yml"))
	for _, want := range []string{"rem_orphaned: false", "rem_unregistered: false", "skip_cleanup: true", "root_dir: /data/Torrents/", `"tv": /data/Torrents/tv`, "pass: !ENV QBT_PASS"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("config.yml lacks %q:\n%s", want, raw)
		}
	}
	if n := strings.Count(strings.Join(d.runs, "\n"), "restart qbit_manage"); n != 1 {
		t.Errorf("restarted %d times, want once (only when the config changed)", n)
	}
}

// fakeSeerr is Seerr's API before and after its setup.
type fakeSeerr struct {
	mu    sync.Mutex
	admin bool
	ready bool           // its setup is finished
	got   map[string]any // last body per method+path
}

func (f *fakeSeerr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var body any
	json.NewDecoder(r.Body).Decode(&body)
	f.got[r.Method+" "+r.URL.Path] = body
	reply := func(v any) { json.NewEncoder(w).Encode(v) }
	switch p := strings.TrimPrefix(r.URL.Path, "/api/v1"); {
	case p == "/settings/public":
		reply(map[string]bool{"initialized": f.ready})
	case p == "/auth/plex":
		f.admin = true
	case !f.admin:
		w.WriteHeader(http.StatusForbidden)
	case p == "/settings/plex" && r.Method == http.MethodGet:
		reply(map[string]any{"ip": "192.168.1.9", "port": 32400})
	case p == "/settings/plex/library/sync":
		reply([]map[string]any{{"id": "1", "name": "TV Shows", "enabled": false}})
	case p == "/settings/sonarr/test":
		reply(map[string]any{"profiles": []map[string]any{{"id": 1, "name": "Any"}, {"id": 7, "name": "WEB-1080p"}, {"id": 8, "name": "Compact 1080p"}},
			"rootFolders": []map[string]any{{"id": 1, "path": "/data/Other"}, {"id": 2, "path": "/data/TV"}}})
	case p == "/settings/sonarr" && r.Method == http.MethodGet:
		reply([]any{})
	}
}

// Seerr is set up end to end: Plex as its admin, the library, Sonarr with
// the quality profile and its library folder, and its public address.
func TestSetupSeerr(t *testing.T) {
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	f := &fakeSeerr{got: map[string]any{}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	off := false
	stk.UpdateService(ctx, "radarr", &off, nil)
	stk.UpdateService(ctx, "seerr", nil, map[string]string{"port_5055": port(srv)})
	folders := func(_ context.Context, rel string) string { return strings.ToUpper(rel) }
	var out bytes.Buffer
	if err := w.SetupSeerr(ctx, &out, folders, "https://seerr.example.com"); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if b := f.got["POST /api/v1/auth/plex"]; b.(map[string]any)["authToken"] != "plextok" {
		t.Errorf("signed in with %v", b)
	}
	if b := f.got["POST /api/v1/settings/plex"].(map[string]any); b["ip"] != "192.168.1.5" || b["port"] != 32400.0 {
		t.Errorf("Plex server = %v", b)
	}
	if _, ok := f.got["PUT /api/v1/settings/plex/library/1"]; !ok {
		t.Error("library not turned on")
	}
	s := f.got["POST /api/v1/settings/sonarr"].(map[string]any)
	if s["hostname"] != "sonarr" || s["activeProfileName"] != "Compact 1080p" || s["activeDirectory"] != "/data/TV" || s["isDefault"] != true {
		t.Errorf("Sonarr = %v", s)
	}
	if b := f.got["POST /api/v1/settings/main"].(map[string]any); b["applicationUrl"] != "https://seerr.example.com" {
		t.Errorf("main = %v", b)
	}
	if _, ok := f.got["POST /api/v1/settings/initialize"]; !ok {
		t.Error("not initialized")
	}
}

// Once Seerr is set up, wiring keeps its Plex server, Sonarr and public
// address current without turning on libraries; before, it leaves Seerr
// alone.
func TestWireSeerr(t *testing.T) {
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	f := &fakeSeerr{got: map[string]any{}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	off := false
	stk.UpdateService(ctx, "radarr", &off, nil)
	stk.UpdateService(ctx, "seerr", nil, map[string]string{"port_5055": port(srv)})
	folders := func(_ context.Context, rel string) string { return strings.ToUpper(rel) }
	var out bytes.Buffer
	r, err := w.start(ctx, folders)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.wireSeerr(ctx, &out); err != nil || len(f.got) != 1 {
		t.Fatalf("before setup: %v, calls %v", err, f.got)
	}
	f.ready, f.admin = true, true
	if err := r.wireSeerr(ctx, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if b := f.got["POST /api/v1/settings/plex"].(map[string]any); b["ip"] != "192.168.1.5" {
		t.Errorf("Plex server = %v", b)
	}
	if _, ok := f.got["POST /api/v1/settings/sonarr"]; !ok {
		t.Error("Sonarr not added")
	}
	for _, k := range []string{"POST /api/v1/settings/plex/library/sync", "POST /api/v1/settings/initialize"} {
		if _, ok := f.got[k]; ok {
			t.Errorf("called %s", k)
		}
	}
}

// SABnzbd gets its folders, categories and server, and Sonarr gets it as a
// download client.
func TestWireSab(t *testing.T) {
	w, stk, dir := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	set := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("apikey") != "sabkey" {
			rw.Write([]byte(`{"error":"API Key Incorrect"}`))
			return
		}
		switch q.Get("mode") {
		case "set_config":
			set[q.Get("section")+"/"+q.Get("keyword")+q.Get("name")] = q.Encode()
		case "get_config":
			rw.Write([]byte(`{"config":{"misc":{"host_whitelist":["sabnzbd"]}}}`))
			return
		}
		rw.Write([]byte(`{"version":"5.1.3"}`))
	}))
	defer srv.Close()
	on := true
	stk.UpdateService(ctx, sabnzbd, &on, map[string]string{"port_8080": port(srv), "server_host": "news.example.com", "server_password": "usenetpw", "aliases": "nzb"})
	stk.UpdateGlobal(ctx, map[string]string{"domain": "example.com"})
	os.MkdirAll(filepath.Join(dir, "appdata", sabnzbd), 0o755)
	os.WriteFile(filepath.Join(dir, "appdata", sabnzbd, "sabnzbd.ini"), []byte("[misc]\nnzb_key = x\napi_key = sabkey\n"), 0o600)
	r, _ := w.start(ctx, func(_ context.Context, rel string) string { return rel })
	var out bytes.Buffer
	if err := r.wireSab(ctx, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if !strings.Contains(set["misc/download_dir"], "value=%2Fscratch%2Fusenet") || !strings.Contains(set["misc/complete_dir"], "value=%2Fdata%2Fusenet") {
		t.Errorf("folders: %v", set)
	}
	// Traefik passes on its names, which SABnzbd refuses unless they're allowed.
	if s := set["misc/host_whitelist"]; !strings.Contains(s, "value=sabnzbd%2C+sabnzbd.example.com%2C+nzb.example.com") {
		t.Errorf("host_whitelist: %q", s)
	}
	if s := set["servers/news.example.com"]; !strings.Contains(s, "password=usenetpw") || !strings.Contains(s, "ssl=1") || !strings.Contains(s, "port=563") {
		t.Errorf("server: %q", s)
	}
	if _, ok := set["categories/tv"]; !ok {
		t.Errorf("categories: %v", set)
	}
}
