package wiring

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store/sqlite"
)

// fakeProwlarr serves a tiny indexer schema and accepts only the right login.
type fakeProwlarr struct {
	mu       sync.Mutex
	added    []provider
	tags     []map[string]any
	blocked  bool // the site is behind Cloudflare
	logReads int
	commands int
}

const schemaJSON = `[
 {"name":"Tracker","definitionName":"tracker","implementation":"Cardigann","privacy":"private","indexerUrls":["https://t.example/","https://t2.example/"],
  "fields":[{"name":"definitionFile","value":"tracker","hidden":"hidden","type":"textbox"},
   {"name":"baseUrl","label":"Base Url","type":"select","value":null},
   {"name":"username","label":"Username","type":"textbox"},
   {"name":"password","label":"Password","type":"password"},
   {"name":"cookie","label":"Cookie","type":"textbox","privacy":"password"},
   {"name":"sort","label":"Sort","type":"select","value":0,"selectOptions":[{"value":0,"name":"created"},{"value":1,"name":"seeders"}]},
   {"name":"info_flaresolverr","label":"FlareSolverr Info","type":"info","value":"May use <b>Cloudflare</b> &amp; friends"},
   {"name":"baseSettings.queryLimit","label":"Query Limit","type":"number","advanced":true}]},
 {"name":"Public","definitionName":"public","implementation":"Cardigann","privacy":"public","fields":[]},
 {"name":"Torznab","implementation":"Torznab","privacy":"private","fields":[]},
 {"name":"Captcha","definitionName":"captcha","implementation":"Cardigann","privacy":"private","fields":[{"name":"c","type":"cardigannCaptcha"}]}
]`

func (f *fakeProwlarr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reply := func(v any) { json.NewEncoder(w).Encode(v) }
	switch path := strings.TrimPrefix(r.URL.Path, "/api/v1"); {
	case path == "/system/status":
		reply(map[string]any{})
	case path == "/indexer/schema":
		w.Write([]byte(schemaJSON))
	case path == "/appprofile":
		reply([]map[string]any{{"id": 7}})
	case path == "/tag" && r.Method == http.MethodPost:
		t := map[string]any{"id": 5.0, "label": "flaresolverr"}
		f.tags = append(f.tags, t)
		reply(t)
	case path == "/tag":
		reply(f.tags)
	case path == "/indexer" && r.Method == http.MethodPost:
		var p provider
		json.NewDecoder(r.Body).Decode(&p)
		tags, _ := p["tags"].([]any)
		switch {
		case p.field("password") != "right":
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`[{"propertyName":"","errorMessage":"Invalid Username/password combination!"}]`))
		case f.blocked && len(tags) == 0:
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`[{"propertyName":"","errorMessage":"Unable to access t.example, blocked by CloudFlare Protection."}]`))
		default:
			p["id"] = float64(len(f.added) + 1)
			f.added = append(f.added, p)
			reply(p)
		}
	case path == "/indexer":
		reply(f.added)
	case path == "/log" && f.logReads == 0:
		f.logReads++ // Prowlarr logs just after it answers
		reply(map[string]any{"records": []any{}})
	case path == "/log":
		reply(map[string]any{"records": []map[string]any{
			{"time": time.Now().UTC(), "message": "HTTP Error - Res: HTTP/2.0 [GET] https://t.example/api: 403.Forbidden (38 bytes)\n{\"error\":\"Invalid passkey\\/username!\"}"},
			{"time": time.Now().Add(-time.Hour).UTC(), "message": "HTTP Error - Res: old\nan older failure"},
		}})
	case path == "/command":
		f.commands++
		reply(map[string]any{"id": 1, "status": "completed"})
	case path == "/indexerstatus":
		reply([]any{})
	default:
		http.NotFound(w, r)
	}
}

func TestIndexers(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cat, _ := catalog.Load()
	st, _ := sqlite.Open(ctx, filepath.Join(dir, "t.db"))
	defer st.Close()
	box, _ := secrets.Open(filepath.Join(dir, "secret.key"))
	stk := stack.NewManager(st, box, cat, stack.Paths{Dir: dir, AppData: dir}, noRunner{})
	fp := &fakeProwlarr{blocked: true}
	srv := httptest.NewServer(fp)
	defer srv.Close()
	stk.UpdateService(ctx, "prowlarr", nil, map[string]string{"port_9696": srv.URL[strings.LastIndex(srv.URL, ":")+1:]})
	off := false
	for _, id := range []string{"sonarr", "radarr"} {
		stk.UpdateService(ctx, id, &off, nil)
	}
	w := New(stk, fakeDocker{})
	w.HostAddr = "127.0.0.1"

	defs, err := w.IndexerDefs(ctx)
	if err != nil || len(defs) != 2 || defs[1].ID != "tracker" {
		t.Fatalf("defs = %+v, %v (only private trackers, no generic feeds)", defs, err)
	}
	f, _ := w.IndexerForm(ctx, "tracker")
	types := map[string]string{}
	for _, fd := range f.Fields {
		types[fd.Name] = fd.Type
	}
	if len(f.Fields) != 6 || types["password"] != "secret" || types["cookie"] != "secret" || types["baseUrl"] != "select" || f.Fields[5].Value != "May use Cloudflare & friends" {
		t.Errorf("form = %+v", f.Fields)
	}
	if f, _ := w.IndexerForm(ctx, "captcha"); f.Unsupported == "" {
		t.Error("a captcha login can't be added from dockarr")
	}

	var rj *Rejected
	if _, err := w.AddIndexer(ctx, "tracker", map[string]any{"sort": 9.0}); !errors.As(err, &rj) {
		t.Errorf("an option that isn't offered must be rejected: %v", err)
	}
	if _, err := w.AddIndexer(ctx, "tracker", map[string]any{"password": "wrong"}); !errors.As(err, &rj) || !strings.Contains(rj.Message, `Invalid Username/password combination! The site said: "Invalid passkey/username!"`) {
		t.Errorf("wrong login = %v", err)
	}
	ix, err := w.AddIndexer(ctx, "tracker", map[string]any{"username": "me", "password": "right", "sort": 1.0})
	if err != nil || !ix.Flaresolverr || len(fp.added) != 1 || fp.commands != 1 {
		t.Fatalf("add = %+v, %v; a Cloudflare site goes through FlareSolverr", ix, err)
	}
	p := fp.added[0]
	if p["appProfileId"] != 7.0 || p.field("baseUrl") != "https://t.example/" || p.field("sort") != 1.0 || p.field("definitionFile") != "tracker" {
		t.Errorf("saved = %v", p)
	}
	list, _ := w.Indexers(ctx)
	if len(list) != 1 || !list[0].Flaresolverr || list[0].Name != "Tracker" {
		t.Errorf("list = %+v", list)
	}
}
