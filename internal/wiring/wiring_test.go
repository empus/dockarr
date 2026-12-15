package wiring

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store/sqlite"
)

// fakeArr is a tiny in-memory Sonarr, Radarr or Prowlarr API.
type fakeArr struct {
	mu        sync.Mutex
	key       string
	host      map[string]any
	mm        map[string]any
	naming    map[string]any
	roots     []map[string]any
	providers map[string][]provider
	tags      []map[string]any
	nextID    float64
	refuse    int // download client saves to refuse as unreachable first
}

func newFakeArr(key string) *fakeArr {
	return &fakeArr{key: key, nextID: 1, providers: map[string][]provider{},
		host:   map[string]any{"id": 1.0, "username": "", "password": "", "bindAddress": "*"},
		mm:     map[string]any{"id": 1.0, "recycleBin": "", "copyUsingHardlinks": true, "setPermissionsLinux": false, "deleteEmptyFolders": false},
		naming: map[string]any{"id": 1.0, "renameEpisodes": false, "renameMovies": false, "standardEpisodeFormat": "{Series Title}"}}
}

var schemas = map[string]string{"downloadclient": "QBittorrent", "applications": "Sonarr Radarr", "indexerProxy": "FlareSolverr"}

func (f *fakeArr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/login" {
		r.ParseForm()
		loc := "/login?loginFailed=true"
		if r.PostForm.Get("username") == f.host["username"] && r.PostForm.Get("password") == f.host["password"] {
			loc = "/"
		}
		http.Redirect(w, r, loc, http.StatusFound)
		return
	}
	if r.Header.Get("X-Api-Key") != f.key {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/api/v3"), "/api/v1")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	reply := func(v any) { json.NewEncoder(w).Encode(v) }
	switch {
	case path == "/system/status":
		reply(map[string]string{"version": "1"})
	case path == "/command":
		w.WriteHeader(http.StatusCreated)
	case path == "/health": // indexer warnings belong to the Indexers step
		reply([]map[string]string{{"source": "IndexerRssCheck", "type": "warning", "message": "No indexers available"}})
	case parts[0] == "config" && parts[1] == "host":
		if r.Method == http.MethodPut {
			f.host = body
		}
		reply(f.host)
	case parts[0] == "config" && parts[1] == "mediamanagement":
		if r.Method == http.MethodPut {
			f.mm = body
		}
		reply(f.mm)
	case parts[0] == "config" && parts[1] == "naming":
		if r.Method == http.MethodPut {
			f.naming = body
		}
		reply(f.naming)
	case path == "/rootfolder":
		if r.Method == http.MethodPost {
			f.roots = append(f.roots, map[string]any{"path": body["path"], "accessible": true})
		}
		reply(f.roots)
	case path == "/tag":
		if r.Method == http.MethodPost {
			body["id"] = f.nextID
			f.nextID++
			f.tags = append(f.tags, body)
			reply(body)
			return
		}
		reply(f.tags)
	case schemas[parts[0]] != "":
		kind := parts[0]
		switch {
		case len(parts) == 2 && parts[1] == "schema":
			var out []provider
			for _, impl := range strings.Fields(schemas[kind]) {
				out = append(out, provider{"implementation": impl, "fields": []any{map[string]any{"name": "host", "value": "localhost"}}})
			}
			reply(out)
		case len(parts) == 2 && parts[1] == "testall":
			reply([]any{})
		case kind == "downloadclient" && f.refuse > 0 && r.Method == http.MethodPost:
			f.refuse--
			w.WriteHeader(http.StatusBadRequest)
			reply([]map[string]string{{"propertyName": "Host", "errorMessage": "Unable to connect to qBittorrent"}})
		case r.Method == http.MethodPost:
			body["id"] = f.nextID
			f.nextID++
			f.providers[kind] = append(f.providers[kind], body)
		case r.Method == http.MethodPut:
			for i, p := range f.providers[kind] {
				if fmt.Sprint(p["id"]) == parts[1] {
					f.providers[kind][i] = body
				}
			}
		default:
			reply(f.providers[kind])
		}
	default:
		http.NotFound(w, r)
	}
}

// fakeBazarr is a tiny Bazarr settings API. Each save merges into the
// settings so far, as Bazarr does; languages and profiles are replaced.
type fakeBazarr struct {
	mu       sync.Mutex
	form     url.Values
	saves    int
	profiles []map[string]any
	version  string // Bazarr's version, e.g. v1.6.3
}

func (f *fakeBazarr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("X-API-KEY") != "bazarrkey" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if f.form == nil {
		f.form = url.Values{"languages-enabled": {"fr"}} // the user's own language stays
		f.profiles = []map[string]any{{"profileId": 3, "name": "French"}}
	}
	v := f.form.Get
	reply := func(x any) { json.NewEncoder(w).Encode(x) }
	switch {
	case r.URL.Path == "/api/system/status":
		reply(map[string]any{"data": map[string]string{"bazarr_version": f.version}})
	case r.URL.Path == "/api/system/settings" && r.Method == http.MethodPost:
		r.ParseForm()
		f.saves++
		for k, vs := range r.PostForm {
			if k == "languages-profiles" {
				f.profiles = nil
				json.Unmarshal([]byte(vs[0]), &f.profiles)
				continue
			}
			f.form[k] = vs
		}
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == "/api/system/settings":
		port := func(id string) int { n := 0; fmt.Sscan(v("settings-"+id+"-port"), &n); return n }
		reply(map[string]any{
			"general": map[string]any{"use_sonarr": v("settings-general-use_sonarr") == "true", "use_radarr": v("settings-general-use_radarr") == "true",
				"serie_default_enabled": v("settings-general-serie_default_enabled") == "true", "movie_default_enabled": v("settings-general-movie_default_enabled") == "true",
				"serie_default_profile": atoi(v("settings-general-serie_default_profile")), "movie_default_profile": atoi(v("settings-general-movie_default_profile")),
				"enabled_providers": f.form["settings-general-enabled_providers"]},
			"auth":   map[string]any{"type": v("settings-auth-type"), "username": v("settings-auth-username"), "password": md5hex(v("settings-auth-password"))},
			"sonarr": map[string]any{"ip": v("settings-sonarr-ip"), "port": port("sonarr"), "apikey": v("settings-sonarr-apikey")},
			"radarr": map[string]any{"ip": v("settings-radarr-ip"), "port": port("radarr"), "apikey": v("settings-radarr-apikey")},
		})
	case r.URL.Path == "/api/system/languages":
		var out []map[string]any
		for _, c := range []string{"en", "fr", "de", "es", "is"} {
			name := map[string]string{"en": "English", "fr": "French", "de": "German", "es": "Spanish", "is": "Icelandic"}[c]
			out = append(out, map[string]any{"code2": c, "name": name, "enabled": slices.Contains(f.form["languages-enabled"], c)})
		}
		reply(out)
	case r.URL.Path == "/api/system/languages/profiles":
		reply(f.profiles)
	case r.URL.Path == "/api/providers":
		var out []map[string]string
		for _, p := range f.form["settings-general-enabled_providers"] {
			out = append(out, map[string]string{"name": p, "status": "Good"})
		}
		reply(map[string]any{"data": out})
	default:
		http.NotFound(w, r)
	}
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

type fakeDocker struct{}

func (fakeDocker) Run(_ context.Context, _ io.Writer, args ...string) (string, error) {
	if args[0] == "inspect" {
		return "running\n", nil
	}
	return "", errors.New("no network") // dockarr isn't joined: host ports are used
}

type noRunner struct{}

func (noRunner) Run(context.Context, io.Writer, ...string) error { return nil }

func TestWireAndCheck(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	st, err := sqlite.Open(ctx, filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	box, _ := secrets.Open(filepath.Join(dir, "secret.key"))
	stk := stack.NewManager(st, box, cat, stack.Paths{Dir: dir, AppData: filepath.Join(dir, "appdata")}, noRunner{})
	stk.UpdateGlobal(ctx, map[string]string{"app_password": "pw"})
	off := false
	for _, id := range []string{"qbit_manage", "cleanuparr", "recyclarr", "seerr"} { // helpers_test.go covers them
		stk.UpdateService(ctx, id, &off, nil)
	}

	fakes := map[string]*fakeArr{}
	for _, id := range []string{"sonarr", "radarr", "prowlarr"} {
		cfg, _ := stk.Config(ctx)
		fakes[id] = newFakeArr(cfg.Services[id].Values["api_key"])
		srv := httptest.NewServer(fakes[id])
		defer srv.Close()
		mf, _ := cat.Get(id)
		stk.UpdateService(ctx, id, nil, map[string]string{catalog.PortKey(mf.Ports[0]): srv.URL[strings.LastIndex(srv.URL, ":")+1:]})
	}
	bz := &fakeBazarr{}
	bsrv := httptest.NewServer(bz)
	defer bsrv.Close()
	stk.UpdateService(ctx, "bazarr", nil, map[string]string{"port_6767": bsrv.URL[strings.LastIndex(bsrv.URL, ":")+1:]})
	os.MkdirAll(filepath.Join(dir, "appdata", "bazarr", "config"), 0o755)
	os.WriteFile(filepath.Join(dir, "appdata", "bazarr", "config", "config.yaml"), []byte("auth:\n  apikey: bazarrkey\n"), 0o600)

	qb := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer qb.Close()
	stk.UpdateService(ctx, "qbittorrent", nil, map[string]string{"port_8080": qb.URL[strings.LastIndex(qb.URL, ":")+1:]})
	fakes["radarr"].refuse = 1 // qBittorrent restarting: Radarr can't reach it at first
	reachWait = time.Millisecond

	w := New(stk, fakeDocker{})
	w.HostAddr, w.Wait = "127.0.0.1", time.Millisecond
	folders := func(_ context.Context, rel string) string { return strings.ToUpper(rel[:1]) + rel[1:] } // the share has TV/, Movies/
	var log bytes.Buffer
	for range 2 { // the second pass must change nothing
		if err := w.Wire(ctx, &log, folders); err != nil {
			t.Fatalf("wire: %v\n%s", err, log.String())
		}
	}
	son := fakes["sonarr"]
	if len(son.roots) != 1 || son.roots[0]["path"] != "/data/Tv" {
		t.Errorf("sonarr roots = %v", son.roots)
	}
	if dc := son.providers["downloadclient"]; len(dc) != 1 || dc[0].field("host") != "gluetun" || dc[0].field("tvCategory") != "tv" || dc[0].field("password") != "pw" {
		t.Errorf("sonarr download clients = %v", dc)
	}
	if dc := fakes["radarr"].providers["downloadclient"]; len(dc) != 1 || !strings.Contains(log.String(), "can't reach qBittorrent yet") {
		t.Errorf("radarr download clients after a refusal = %v\n%s", dc, log.String())
	}
	if son.mm["recycleBin"] != "/data/Recycle" || son.host["username"] != "admin" {
		t.Errorf("sonarr mm = %v, host = %v", son.mm, son.host)
	}
	if son.naming["renameEpisodes"] != true || fakes["radarr"].naming["renameMovies"] != true || son.naming["standardEpisodeFormat"] != "{Series Title}" {
		t.Errorf("naming: sonarr %v, radarr %v", son.naming, fakes["radarr"].naming)
	}
	pr := fakes["prowlarr"]
	if apps := pr.providers["applications"]; len(apps) != 2 || apps[0].field("baseUrl") != "http://sonarr:8989" || apps[1].field("prowlarrUrl") != "http://prowlarr:9696" {
		t.Errorf("prowlarr apps = %v", apps)
	}
	if px := pr.providers["indexerProxy"]; len(px) != 1 || len(px[0]["tags"].([]any)) != 1 || len(pr.tags) != 1 {
		t.Errorf("prowlarr proxies = %v, tags = %v", px, pr.tags)
	}
	if bz.form.Get("settings-sonarr-ip") != "sonarr" || bz.form.Get("settings-radarr-port") != "7878" || bz.form.Get("settings-general-hostname") != "bazarr" {
		t.Errorf("bazarr form = %v", bz.form)
	}
	if langs := bz.form["languages-enabled"]; !slices.Equal(langs, []string{"fr", "en"}) {
		t.Errorf("bazarr languages = %v; the user's must stay", langs)
	}
	if len(bz.profiles) != 2 || bz.profiles[1]["name"] != "English" || bz.form.Get("settings-general-serie_default_profile") != "4" {
		t.Errorf("bazarr profiles = %v, default %s", bz.profiles, bz.form.Get("settings-general-serie_default_profile"))
	}
	if bz.saves != 3 { // login and connections twice, subtitles once
		t.Errorf("bazarr saved %d times", bz.saves)
	}

	for _, f := range w.Check(ctx, folders) {
		if f.Status != OK {
			t.Errorf("%s: %s %s", f.Label, f.Status, f.Detail)
		}
	}
	stk.UpdateGlobal(ctx, map[string]string{"app_password": "changed"})
	for _, f := range w.Check(ctx, folders) {
		if f.ID == "sonarr" && (f.Status != Fail || !strings.Contains(f.Detail, "login")) {
			t.Errorf("changed password: %s %s", f.Status, f.Detail)
		}
	}
}

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestFingerprint(t *testing.T) {
	cat, _ := catalog.Load()
	cfg := &stack.Config{
		Global:   map[string]string{"recycle_days": "7", "tz": "Etc/UTC"},
		Services: map[string]*stack.ServiceConfig{"sonarr": {Enabled: true, Values: map[string]string{"rename": "true"}}},
	}
	before := Fingerprint(cat, cfg)
	cfg.Global["tz"] = "Australia/Brisbane" // not sent to the apps
	if Fingerprint(cat, cfg) != before {
		t.Error("an unwired setting changed the fingerprint")
	}
	// A Live TV app that's off doesn't count, so adding them to the catalog
	// doesn't change an existing install's fingerprint.
	cfg.Services["tunarr"] = &stack.ServiceConfig{Values: map[string]string{"subdomain": "tunarr"}}
	if Fingerprint(cat, cfg) != before {
		t.Error("a Live TV app that's off changed the fingerprint")
	}
	cfg.Services["tunarr"].Enabled = true
	if Fingerprint(cat, cfg) == before {
		t.Error("turning on a Live TV app didn't change the fingerprint")
	}
	delete(cfg.Services, "tunarr")
	cfg.Services["sonarr"].Values["rename"] = "false"
	if Fingerprint(cat, cfg) == before {
		t.Error("an app setting didn't change the fingerprint")
	}
	cfg.Services["sonarr"].Values["rename"] = "true"
	cfg.Global["recycle_days"] = "30"
	if Fingerprint(cat, cfg) == before {
		t.Error("a shared setting didn't change the fingerprint")
	}
}
