package nas

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

// truenasAnswers are TrueNAS 25.x answers in the documented shapes (not
// captured from a real box): a mirror resilvering after a disk failed, and
// two alerts, one dismissed.
var truenasAnswers = map[string]string{
	"system.info": `{"version":"25.10.1","hostname":"truenas","model":"","physmem":34359738368,"uptime_seconds":86400}`,
	"pool.query": `[{"name":"tank","status":"DEGRADED","healthy":false,"size":16000000000000,"allocated":4000000000000,
		"scan":{"function":"RESILVER","state":"SCANNING","percentage":42.5,"errors":0},
		"topology":{"data":[{"type":"MIRROR","status":"DEGRADED","children":[
			{"type":"DISK","disk":"sda","status":"ONLINE","stats":{"read_errors":0,"write_errors":0,"checksum_errors":0}},
			{"type":"DISK","disk":"sdb","status":"FAULTED","stats":{"read_errors":3,"write_errors":0,"checksum_errors":3}}]}]}}]`,
	"disk.query":        `[{"name":"sda","model":"WDC WD80EFZZ","size":8000000000000},{"name":"sdb","model":"WDC WD80EFZZ","size":8000000000000},{"name":"nvme0n1","model":"Samsung 980","size":500000000000}]`,
	"disk.temperatures": `{"sda":38,"sdb":null,"nvme0n1":45}`,
	"alert.list": `[{"level":"CRITICAL","formatted":"Pool tank state is DEGRADED","dismissed":false,"datetime":{"$date":1796600000000}},
		{"level":"WARNING","formatted":"Old alert","dismissed":true,"datetime":{"$date":1796500000000}}]`,
}

func truenasServer(t *testing.T) *httptest.Server {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/current" {
			http.NotFound(w, r)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		authed := false
		for {
			_, b, err := c.Read(r.Context())
			if err != nil {
				return
			}
			var req struct {
				ID     int             `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			json.Unmarshal(b, &req)
			out := map[string]any{"jsonrpc": "2.0", "id": req.ID}
			switch {
			case req.Method == "auth.login_ex":
				authed = strings.Contains(string(req.Params), `"api_key":"1-key"`) && strings.Contains(string(req.Params), `"username":"dockarr"`)
				out["result"] = map[string]string{"response_type": map[bool]string{true: "SUCCESS", false: "AUTH_ERR"}[authed]}
			case !authed:
				out["error"] = map[string]any{"code": 13, "message": "Not authenticated", "data": map[string]string{"reason": "Not authenticated"}}
			case truenasAnswers[req.Method] != "":
				out["result"] = json.RawMessage(truenasAnswers[req.Method])
			default:
				out["error"] = map[string]any{"code": -32601, "message": "Method not found"}
			}
			// An unrelated event first, as TrueNAS sends them between answers.
			c.Write(r.Context(), websocket.MessageText, []byte(`{"jsonrpc":"2.0","method":"collection_update","params":{}}`))
			reply, _ := json.Marshal(out)
			c.Write(r.Context(), websocket.MessageText, reply)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestTrueNAS(t *testing.T) {
	srv := truenasServer(t)
	p, err := New(Config{Kind: TrueNAS, URL: srv.URL, Username: "dockarr", APIKey: "1-key", SkipTLSVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s := r.System; s.Name != "truenas" || s.Model != "TrueNAS" || s.Version != "TrueNAS 25.10.1" || *s.MemTotal != 34359738368 || s.Started == nil {
		t.Errorf("System = %+v", s)
	}
	pool := r.Pools[0]
	if pool.Name != "tank" || pool.Level != "MIRROR" || pool.State != Degraded || pool.Status != "Resilvering" || *pool.Progress != 42 || pool.Used != 4e12 {
		t.Errorf("Pool = %+v", pool)
	}
	if len(r.Disks) != 3 {
		t.Fatalf("Disks = %+v", r.Disks)
	}
	if d := r.Disks[0]; !d.OK || d.Pool != "tank" || *d.Temp != 38 || d.Status != "Online" {
		t.Errorf("sda = %+v", d)
	}
	if d := r.Disks[1]; d.OK || d.Status != "Faulted" || d.Temp != nil || strings.Join(d.Risks, ", ") != "3 read errors, 3 checksum errors" {
		t.Errorf("sdb = %+v", d)
	}
	if d := r.Disks[2]; !d.OK || d.Pool != "" || d.Status != "Not in a pool" {
		t.Errorf("nvme0n1 = %+v", d)
	}
	if !r.AlertsSupported || len(r.Alerts) != 1 || r.Alerts[0].Level != "critical" || r.Alerts[0].Message != "Pool tank state is DEGRADED" {
		t.Errorf("Alerts = %+v", r.Alerts)
	}
	got := Problems(r, Limits{WarnPct: 85, FullPct: 95, DiskTemp: 55, Forward: "critical"})
	if len(got) != 3 || got[0].Subject != "NAS tank" || got[1].Subject != "NAS disk sdb" || got[2].Subject != AlertsSubject {
		t.Errorf("Problems = %+v", got)
	}
}

func TestTrueNASErrors(t *testing.T) {
	srv := truenasServer(t)
	read := func(cfg Config) error {
		p, err := New(cfg)
		if err != nil {
			return err
		}
		_, err = p.Read(context.Background())
		return err
	}
	if err := read(Config{Kind: TrueNAS, URL: srv.URL, Username: "dockarr", APIKey: "wrong", SkipTLSVerify: true}); !errors.Is(err, ErrAuth) {
		t.Errorf("wrong key: %v", err)
	}
	if err := read(Config{Kind: TrueNAS, URL: strings.Replace(srv.URL, "https", "http", 1), APIKey: "1-key"}); err == nil || !strings.Contains(err.Error(), "revokes") {
		t.Errorf("plain HTTP: %v", err)
	}
	if err := read(Config{Kind: TrueNAS, URL: srv.URL, Username: "dockarr", APIKey: "1-key"}); err == nil || !strings.Contains(err.Error(), "Skip certificate verification") {
		t.Errorf("self-signed: %v", err)
	}
}
