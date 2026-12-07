package nas

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// unraidServer answers GraphQL queries in the shapes of Unraid 7.2's schema
// (not captured from a real server): a started array with one disk
// disabled and a parity check running. Queries for fields an older release
// lacks get errors, like a real server would.
func unraidServer(t *testing.T, old bool) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/graphql" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("X-Api-Key") != "key" {
			w.Write([]byte(`{"errors":[{"message":"Unauthorized","extensions":{"code":"UNAUTHENTICATED"}}]}`))
			return
		}
		var req struct{ Query string }
		json.NewDecoder(r.Body).Decode(&req)
		switch q := req.Query; {
		case strings.Contains(q, "parityCheckStatus"):
			if old {
				w.Write([]byte(`{"errors":[{"message":"Cannot query field \"parityCheckStatus\" on type \"UnraidArray\"."}]}`))
				return
			}
			w.Write([]byte(`{"data":{"array":{"parityCheckStatus":{"status":"RUNNING","progress":37.2,"running":true,"errors":0}}}}`))
		case strings.Contains(q, "capacity"):
			w.Write([]byte(`{"data":{"array":{"state":"STARTED",
				"capacity":{"kilobytes":{"total":"23437500000","used":"11718750000","free":"11718750000"}},
				"parities":[{"name":"parity","device":"sdb","size":11718750000,"status":"DISK_OK","temp":34,"numErrors":0}],
				"disks":[{"name":"disk1","device":"sdc","size":11718750000,"status":"DISK_OK","temp":null,"numErrors":0},
					{"name":"disk2","device":"sdd","size":11718750000,"status":"DISK_DSBL","temp":0,"numErrors":42},
					{"name":"disk3","device":"","size":0,"status":"DISK_NP","temp":null,"numErrors":0}],
				"caches":[{"name":"cache","device":"nvme0n1","size":976562500,"status":"DISK_OK","temp":41,"numErrors":0}]}}}`))
		case strings.Contains(q, "info"):
			w.Write([]byte(`{"data":{"info":{"os":{"hostname":"tower","uptime":"2026-12-01T08:00:00.000Z"},"versions":{"core":{"unraid":"7.2.0"}}}}}`))
		case strings.Contains(q, "notifications"):
			w.Write([]byte(`{"data":{"notifications":{"list":[{"title":"Unraid Status","subject":"Disk 2 in error state","description":"disk2 (sdd) is disabled","importance":"ALERT","timestamp":"2026-12-07T01:02:03.000Z"}]}}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestUnraid(t *testing.T) {
	p, err := New(Config{Kind: Unraid, URL: unraidServer(t, false).URL, APIKey: "key"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s := r.System; s.Name != "tower" || s.Version != "Unraid 7.2.0" || s.Started == nil {
		t.Errorf("System = %+v", s)
	}
	pool := r.Pools[0]
	if pool.State != Degraded || pool.Status != "Parity check" || *pool.Progress != 37 || pool.Total != 23437500000*1024 {
		t.Errorf("Pool = %+v", pool)
	}
	if len(r.Disks) != 4 {
		t.Fatalf("Disks (the empty slot left out) = %+v", r.Disks)
	}
	if d := r.Disks[1]; !d.OK || d.Temp != nil || d.Status != "Optimal" {
		t.Errorf("disk1, spun down = %+v", d)
	}
	if d := r.Disks[2]; d.OK || d.Status != "Disabled" || d.Temp != nil || d.Risks[0] != "42 read errors" {
		t.Errorf("disk2 = %+v", d)
	}
	if d := r.Disks[3]; d.Pool != "Cache" || *d.Temp != 41 {
		t.Errorf("cache = %+v", d)
	}
	if !r.AlertsSupported || len(r.Alerts) != 1 || r.Alerts[0].Level != "critical" || r.Alerts[0].Message != "Disk 2 in error state: disk2 (sdd) is disabled" {
		t.Errorf("Alerts = %+v", r.Alerts)
	}

	// An older release without the parity check field still reads.
	p, _ = New(Config{Kind: Unraid, URL: unraidServer(t, true).URL, APIKey: "key"})
	if r, err := p.Read(context.Background()); err != nil || r.Pools[0].Progress != nil || r.Pools[0].State != Degraded {
		t.Errorf("older release: %+v, %v", r.Pools, err)
	}
	p, _ = New(Config{Kind: Unraid, URL: unraidServer(t, false).URL, APIKey: "wrong"})
	if _, err := p.Read(context.Background()); !errors.Is(err, ErrAuth) {
		t.Errorf("wrong key: %v", err)
	}
}
