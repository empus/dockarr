package wiring

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
	"go.yaml.in/yaml/v3"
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
	// status, when set, answers inspect for a container instead of "running".
	status map[string]string
}

func (d *recDocker) Run(_ context.Context, _ io.Writer, args ...string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.runs = append(d.runs, strings.Join(args, " "))
	if args[0] == "inspect" {
		if st, ok := d.status[args[len(args)-1]]; ok {
			return st + "\n", nil
		}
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

// qbit_manage gets a config with tagging on and nothing deleted, written
// once per change.
func TestQbitManageConfig(t *testing.T) {
	d := &recDocker{}
	w, stk, dir := newTestWirer(t, d)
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

	if strings.Contains(string(raw), "share_limits:\n") || !strings.Contains(string(raw), "share_limits: false") {
		t.Errorf("no preset, but share limits are set:\n%s", raw)
	}

	// A preset adds share limits for Sonarr's and Radarr's categories that
	// stop torrents, never remove them, and keeps private ones 14 days.
	stk.UpdateService(ctx, "qbit_manage", nil, map[string]string{"seeding": "balanced"})
	same := func(_ context.Context, rel string) string { return rel }
	// Before connecting, the change shows as a diff of config.yml.
	changes, err := w.ConfigChanges(ctx, same)
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0].Diff, "+  share_limits: true") {
		t.Fatalf("ConfigChanges = %+v, %v; want config.yml's share limits turned on", changes, err)
	}
	r, _ = w.start(ctx, same)
	if err := r.wireQbitManage(ctx, &out); err != nil {
		t.Fatal(err)
	}
	if changes, err := w.ConfigChanges(ctx, same); err != nil || len(changes) != 0 {
		t.Errorf("after connecting, ConfigChanges = %+v, %v; want none", changes, err)
	}
	raw, _ = os.ReadFile(filepath.Join(dir, "appdata", "qbit_manage", "config.yml"))
	var cfg struct {
		Commands    map[string]any
		Settings    map[string]any
		ShareLimits map[string]map[string]any `yaml:"share_limits"`
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("config.yml isn't valid YAML: %v\n%s", err, raw)
	}
	priv, pub := cfg.ShareLimits["private"], cfg.ShareLimits["public"]
	if cfg.Commands["share_limits"] != true || cfg.Settings["private_tag"] != "private" || priv == nil || pub == nil {
		t.Fatalf("share limits missing:\n%s", raw)
	}
	for _, g := range []map[string]any{priv, pub} {
		if g["cleanup"] != false || g["share_limit_action"] != "Stop" || fmt.Sprint(g["categories"]) != "[tv movies]" {
			t.Errorf("group = %v", g)
		}
	}
	if priv["min_seeding_time"] != "14d" || priv["max_seeding_time"] != "30d" || pub["max_seeding_time"] != "7d" || pub["max_ratio"] != 1.0 {
		t.Errorf("private %v, public %v", priv, pub)
	}
}

// Cleanuparr's setup calls answer 409 while its setup is open and 403 once
// it's finished; both mean it was set up before. Other errors still count.
func TestSetUpBefore(t *testing.T) {
	for code, want := range map[int]bool{409: true, 403: true, 401: false, 500: false} {
		if got := setUpBefore(&statusError{code: code}); got != want {
			t.Errorf("HTTP %d: %v, want %v", code, got, want)
		}
	}
	if setUpBefore(nil) {
		t.Error("no error counts as set up before")
	}
}

// Cleanuparr's stall rule is added and turned on with the setting, and only
// dockarr's rule is turned off without it.
func TestWireStalled(t *testing.T) {
	var mu sync.Mutex
	qc := map[string]any{"enabled": false, "cronExpression": "0 0/5 * * * ?"}
	rules := []map[string]any{{"id": "u1", "name": "Mine", "enabled": true}}
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		switch r.Method + " " + r.URL.Path {
		case "GET /queue-rules/stall":
			json.NewEncoder(w).Encode(rules)
		case "POST /queue-rules/stall":
			body["id"] = "d1"
			rules = append(rules, body)
		case "PUT /queue-rules/stall/d1":
			rules[1] = body
		case "GET /configuration/queue_cleaner":
			json.NewEncoder(w).Encode(qc)
		case "PUT /configuration/queue_cleaner":
			qc = body
		default:
			http.Error(w, "unexpected", http.StatusNotFound)
		}
	}))
	defer srv.Close()
	a := api{http: srv.Client(), base: srv.URL}
	ctx := context.Background()
	if err := wireStalled(ctx, io.Discard, a, false); err != nil || len(calls) != 1 {
		t.Fatalf("off with no rule of dockarr's: %v %v", err, calls)
	}
	for range 2 {
		if err := wireStalled(ctx, io.Discard, a, true); err != nil {
			t.Fatal(err)
		}
	}
	if qc["enabled"] != true || qc["cronExpression"] != "0 0/5 * * * ?" || len(rules) != 2 || rules[1]["name"] != stallRule ||
		rules[1]["deletePrivateTorrentsFromClient"] != false || rules[1]["enabled"] != true {
		t.Fatalf("on: cleaner %v, rules %v", qc, rules)
	}
	if n := strings.Count(strings.Join(calls, "\n"), "POST"); n != 1 {
		t.Errorf("rule added %d times", n)
	}
	if err := wireStalled(ctx, io.Discard, a, false); err != nil {
		t.Fatal(err)
	}
	if rules[1]["enabled"] != false || rules[0]["enabled"] != true || qc["enabled"] != true {
		t.Errorf("off: rules %v, cleaner %v", rules, qc)
	}
}

// fakeSeerr is Seerr's API before and after its setup.
type fakeSeerr struct {
	mu    sync.Mutex
	admin bool
	ready bool           // its setup is finished
	got   map[string]any // last body per method+path
	anime bool           // Sonarr has the anime profile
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
		profiles := []map[string]any{{"id": 1, "name": "Any"}, {"id": 7, "name": "WEB-1080p"}, {"id": 8, "name": "Compact 1080p"}}
		if f.anime {
			profiles = append(profiles, map[string]any{"id": 9, "name": "[Anime] Remux-1080p"})
		}
		reply(map[string]any{"profiles": profiles,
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
	misc := map[string]any{"host_whitelist": []string{"sabnzbd"}}
	refuse := false                // SABnzbd won't change its download folder
	queued, last := 0, "Completed" // jobs in the queue; the newest finished job's status
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("apikey") != "sabkey" {
			rw.Write([]byte(`{"error":"API Key Incorrect"}`))
			return
		}
		switch q.Get("mode") {
		case "set_config":
			set[q.Get("section")+"/"+q.Get("keyword")+q.Get("name")] = q.Encode()
			if k := q.Get("keyword"); strings.HasSuffix(k, "_dir") && !(refuse && k == "download_dir") {
				misc[k] = q.Get("value")
			}
		case "get_config":
			json.NewEncoder(rw).Encode(map[string]any{"config": map[string]any{"misc": misc}})
			return
		case "queue":
			fmt.Fprintf(rw, `{"queue":{"noofslots_total":%d}}`, queued)
			return
		case "history":
			fmt.Fprintf(rw, `{"history":{"slots":[{"status":%q},{"status":"Completed"},{"status":"Failed"}]}}`, last)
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
	refuse, misc["download_dir"] = true, "Downloads/incomplete"
	delete(set, "servers/news.example.com")
	err := r.wireSab(ctx, &out)
	if err == nil || !strings.Contains(err.Error(), "go to Downloads/incomplete, not /scratch/usenet") || !strings.Contains(err.Error(), "Prepare folder") {
		t.Errorf("a folder SABnzbd didn't take: %v", err)
	}
	if _, ok := set["servers/news.example.com"]; !ok {
		t.Errorf("the rest wasn't set up after the folder failed: %v", set)
	}
	// It won't change it while jobs are queued or unpacking, and says so.
	queued, last = 2, "Extracting"
	if err := r.wireSab(ctx, &out); err == nil || !strings.Contains(err.Error(), "it has 3 jobs. dockarr's self-heal moves it") {
		t.Errorf("busy SABnzbd: %v", err)
	}
}
