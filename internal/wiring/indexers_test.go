package wiring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
 {"name":"Torrent RSS Feed","implementation":"Torrent RSS Feed","privacy":"private","fields":[]},
 {"name":"Anthelion","implementation":"Torznab","definitionName":"Torznab","protocol":"torrent","privacy":"private","indexerUrls":[""],"description":"Anthelion (ANT) is a Private Torrent Tracker for MOVIES",
  "fields":[{"name":"baseUrl","label":"Url","type":"textbox","value":"https://anthelion.me"},{"name":"apiKey","label":"API Key","type":"textbox","privacy":"apiKey"}]},
 {"name":"Generic Torznab","implementation":"Torznab","definitionName":"Torznab","protocol":"torrent","privacy":"private","indexerUrls":[""],"description":"A Newznab-like api for torrents.",
  "fields":[{"name":"baseUrl","label":"Url","type":"textbox","value":""},{"name":"apiKey","label":"API Key","type":"textbox","privacy":"apiKey"}]},
 {"name":"Captcha","definitionName":"captcha","implementation":"Cardigann","privacy":"private","fields":[{"name":"c","type":"cardigannCaptcha"}]},
 {"name":"NZBgeek","implementation":"Newznab","definitionName":"Newznab","protocol":"usenet","privacy":"private","indexerUrls":[""],"description":"Newznab is an API search specification for Usenet",
  "fields":[{"name":"baseUrl","label":"Url","type":"textbox","value":"https://api.nzbgeek.info"},{"name":"apiKey","label":"API Key","type":"textbox","privacy":"apiKey"},
   {"name":"categories","label":"Categories","type":"select","value":[]}]},
 {"name":"Generic Newznab","implementation":"Newznab","definitionName":"Newznab","protocol":"usenet","privacy":"private","indexerUrls":[""],"description":"Newznab is an API search specification for Usenet",
  "fields":[{"name":"baseUrl","label":"Url","type":"textbox","value":""},{"name":"apiKey","label":"API Key","type":"textbox","privacy":"apiKey"},
   {"name":"categories","label":"Categories","type":"select","value":[]}]}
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
		case p.field("password") != nil && p.field("password") != "right":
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
	case strings.HasPrefix(path, "/indexer/") && path != "/indexer/test":
		var id int
		fmt.Sscanf(strings.TrimPrefix(path, "/indexer/"), "%d", &id)
		if id < 1 || id > len(f.added) || f.added[id-1] == nil {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodDelete:
			f.added[id-1] = nil
		case http.MethodPut:
			var p provider
			json.NewDecoder(r.Body).Decode(&p)
			if pw := p.field("password"); pw != "********" && pw != "right" {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`[{"errorMessage":"Invalid login"}]`))
				return
			}
			f.added[id-1] = p
		default: // Prowlarr masks secrets
			b, _ := json.Marshal(f.added[id-1])
			var p provider
			json.Unmarshal(b, &p)
			p.set("password", "********")
			reply(p)
		}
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
	var names []string
	for _, d := range defs {
		names = append(names, d.Name+"/"+d.Protocol)
	}
	if err != nil || strings.Join(names, ",") != "Anthelion/torrent,Captcha/torrent,Custom Newznab indexer/usenet,Custom Torznab indexer/torrent,NZBgeek/usenet,Public/torrent,Tracker/torrent" {
		t.Fatalf("defs = %v, %v (private and public trackers, Usenet indexers and a custom one of each, no RSS feeds)", names, err)
	}
	if !defs[5].Public || defs[6].Public || defs[4].Public {
		t.Errorf("only public trackers are public: %+v", defs)
	}
	if !defs[2].Custom || defs[2].ID != "custom:usenet" || defs[4].ID != "Newznab:NZBgeek" || defs[4].Description != "Newznab API at api.nzbgeek.info" {
		t.Errorf("defs = %+v", defs)
	}
	geek, _ := w.IndexerForm(ctx, "Newznab:NZBgeek")
	if len(geek.Fields) != 4 || geek.Fields[3].Value != 1 || geek.Fields[0].Value != "NZBgeek" || geek.Fields[1].Value != "https://api.nzbgeek.info" ||
		geek.Fields[1].Type != "text" || geek.Fields[1].Label != "URL" || geek.Fields[2].Type != "secret" || geek.Protocol != "usenet" {
		t.Errorf("NZBgeek form = %+v (its name, its address filled in, an API key)", geek)
	}
	if other, _ := w.IndexerForm(ctx, "custom:usenet"); len(other.Fields) != 4 || other.Fields[0].Name != nameField || other.Fields[0].Value != "" || other.Fields[1].Value != "" {
		t.Errorf("custom Newznab form = %+v (a name, its address and an API key)", other.Fields)
	}
	if _, err := w.AddIndexer(ctx, "custom:torrent", map[string]any{"baseUrl": "https://t.example"}); err == nil || !strings.Contains(err.Error(), "name") {
		t.Errorf("a custom indexer needs a name: %v", err)
	}
	if _, err := w.AddIndexer(ctx, "custom:usenet", map[string]any{nameField: "My NZB", "baseUrl": "https://nzb.example", "apiKey": "k", "password": "right"}); err == nil {
		t.Error("accepted a field the indexer doesn't have")
	}
	f, _ := w.IndexerForm(ctx, "tracker")
	types := map[string]string{}
	for _, fd := range f.Fields {
		types[fd.Name] = fd.Type
	}
	if len(f.Fields) != 8 || f.Fields[7].Value != 10 || types["password"] != "secret" || types["cookie"] != "secret" || types["baseUrl"] != "select" || f.Fields[6].Value != "May use Cloudflare & friends" || f.Fields[0].Value != "Tracker" {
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
	if p["appProfileId"] != 7.0 || p["priority"] != 10.0 || p.field("baseUrl") != "https://t.example/" || p.field("sort") != 1.0 || p.field("definitionFile") != "tracker" {
		t.Errorf("saved = %v", p)
	}
	list, _ := w.Indexers(ctx)
	if len(list) != 1 || !list[0].Flaresolverr || list[0].Name != "Tracker" || list[0].Protocol != "torrent" || list[0].Host != "t.example" {
		t.Errorf("list = %+v", list)
	}

	// Editing: secrets come back empty, and an empty one keeps the saved value.
	ef, err := w.IndexerSettings(ctx, 1)
	for _, fd := range ef.Fields {
		if fd.Name == "password" && (fd.Value != "" || !fd.Saved) {
			t.Errorf("password field = %+v, %v", fd, err)
		}
	}
	for _, bad := range []any{0.0, 26.0, 2.5} {
		if _, err := w.UpdateIndexer(ctx, 1, map[string]any{priorityField: bad}); !errors.As(err, &rj) {
			t.Errorf("priority %v = %v", bad, err)
		}
	}
	if _, err := w.UpdateIndexer(ctx, 1, map[string]any{nameField: " My tracker ", priorityField: 3.0, "username": "me2", "password": ""}); err != nil {
		t.Fatal(err)
	}
	if p := fp.added[0]; p.field("username") != "me2" || p.field("password") != "********" || p["name"] != "My tracker" || p["priority"] != 3.0 {
		t.Errorf("updated = %v", p)
	}
	if _, err := w.UpdateIndexer(ctx, 1, map[string]any{"password": "bad"}); !errors.As(err, &rj) {
		t.Errorf("a wrong login on edit = %v", err)
	}
	if err := w.RemoveIndexer(ctx, 1); err != nil || fp.added[0] != nil {
		t.Errorf("remove = %v", err)
	}
	if err := w.RemoveIndexer(ctx, 1); !errors.As(err, &rj) {
		t.Errorf("removing it twice = %v", err)
	}

	// A public tracker needs no login, starts below private trackers, and
	// goes through FlareSolverr when Cloudflare blocks it.
	if pf, _ := w.IndexerForm(ctx, "public"); pf.Fields[len(pf.Fields)-1].Value != maxPriority || !pf.Public {
		t.Errorf("public form = %+v", pf)
	}
	ix, err = w.AddIndexer(ctx, "public", map[string]any{})
	if err != nil || !ix.Flaresolverr || ix.Priority != maxPriority || fp.added[1]["priority"] != 25.0 {
		t.Errorf("public add = %+v, %v", ix, err)
	}
}
