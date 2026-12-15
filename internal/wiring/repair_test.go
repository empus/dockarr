package wiring

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/empus/dockarr/internal/catalog"
)

// A repair changes just its one field in just its one app: Radarr's
// qBittorrent category, with the client's other fields, Radarr's login and
// its recycle bin left as they are, and Sonarr not called at all.
func TestRepair(t *testing.T) {
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	cat, _ := catalog.Load()
	var mu sync.Mutex
	var writes []string
	fakes := map[string]*fakeArr{}
	for _, id := range []string{"radarr", "sonarr"} {
		cfg, _ := stk.Config(ctx)
		f := newFakeArr(cfg.Services[id].Values["api_key"])
		fakes[id] = f
		srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.URL.Path != "/login" && !strings.HasSuffix(r.URL.Path, "/testall") { // testall only tests
				mu.Lock()
				writes = append(writes, id+" "+r.Method+" "+r.URL.Path)
				mu.Unlock()
			}
			f.ServeHTTP(rw, r)
		}))
		defer srv.Close()
		mf, _ := cat.Get(id)
		stk.UpdateService(ctx, id, nil, map[string]string{catalog.PortKey(mf.Ports[0]): port(srv)})
	}
	qb := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer qb.Close()
	stk.UpdateService(ctx, "qbittorrent", nil, map[string]string{"port_8080": port(qb)})

	rad := fakes["radarr"]
	rad.host["username"], rad.host["password"] = "someone", "theirs"
	rad.mm["recycleBin"] = "/elsewhere"
	rad.providers["downloadclient"] = []provider{{"id": 1.0, "implementation": "QBittorrent", "name": "qBittorrent",
		"fields": []any{map[string]any{"name": "host", "value": "my-qbit"}, map[string]any{"name": "movieCategory", "value": "movies-radarr"}}}}

	var out bytes.Buffer
	if err := w.Repair(ctx, &out, func(_ context.Context, rel string) string { return rel }, "radarr", []string{RepairQbitCategory}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if len(writes) != 1 || writes[0] != "radarr PUT /api/v3/downloadclient/1" {
		t.Errorf("writes = %v, want only Radarr's download client", writes)
	}
	dc := rad.providers["downloadclient"][0]
	if dc.field("movieCategory") != "movies" || dc.field("host") != "my-qbit" {
		t.Errorf("download client = %v", dc)
	}
	if rad.host["username"] != "someone" || rad.mm["recycleBin"] != "/elsewhere" {
		t.Errorf("other settings changed: host %v, mm %v", rad.host, rad.mm)
	}
	if !strings.Contains(out.String(), "qBittorrent category movies-radarr → movies") {
		t.Errorf("output: %s", out.String())
	}

	for _, bad := range [][]string{{"nosuch"}, {RepairQbitCategory, "nosuch"}} {
		if err := w.Repair(ctx, &out, nil, "radarr", bad); err == nil || !strings.Contains(err.Error(), "unknown repair") {
			t.Errorf("repairs %v: err %v", bad, err)
		}
	}
	if err := w.Repair(ctx, &out, nil, "bazarr", []string{RepairQbitCategory}); err == nil {
		t.Error("bazarr has no repairs, but the repair ran")
	}
}
