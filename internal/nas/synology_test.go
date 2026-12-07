package nas

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// synologyAnswers are DSM 7.2 answers in the shapes DSM's own UI gets (not
// captured from a real box): an SHR volume being scrubbed, and a disk whose
// SMART test failed.
var synologyAnswers = map[string]string{
	"SYNO.DSM.Info": `{"model":"DS920+","ram":4096,"temperature":41,"uptime":86400,"version_string":"DSM 7.2.2-72806 Update 3"}`,
	"SYNO.Core.System.Utilization": `{"cpu":{"user_load":7,"system_load":3,"other_load":1},
		"memory":{"memory_size":4194304,"avail_real":1048576,"cached":1048576},
		"network":[{"device":"total","rx":125000,"tx":2500},{"device":"eth0","rx":125000,"tx":2500}]}`,
	"SYNO.Storage.CGI.Storage": `{
		"volumes":[{"id":"volume_1","status":"background_scrubbing","pool_path":"reuse_1","size":{"total":"15993489408000","used":"9596093644800"}}],
		"storagePools":[{"id":"reuse_1","device_type":"shr_2","progress":{"percent":"37","step":"data_scrubbing"}}],
		"disks":[
			{"id":"sata1","name":"Drive 1","model":"HAT5300-8T  ","used_by":"reuse_1","size_total":"8001563222016","status":"normal","smart_status":"normal","temp":36,"exceed_bad_sector_thr":false,"below_remain_life_thr":false},
			{"id":"sata2","name":"Drive 2","model":"HAT5300-8T","used_by":"reuse_1","size_total":"8001563222016","status":"normal","smart_status":"failing","temp":58,"exceed_bad_sector_thr":true,"below_remain_life_thr":false},
			{"id":"nvme0n1","name":"M.2 Drive 1","model":"SNV3410-400G","used_by":"","size_total":"400088457216","status":"not_initialized","smart_status":"normal","temp":0}]}`,
}

func synologyServer(t *testing.T, calls *[]string) *httptest.Server {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/webapi/entry.cgi" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		r.ParseForm()
		api, method := r.PostForm.Get("api"), r.PostForm.Get("method")
		*calls = append(*calls, api+"."+method)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch {
		case api == "SYNO.API.Auth" && method == "login":
			if r.PostForm.Get("account") != "dockarr" || r.PostForm.Get("passwd") != "secret" {
				w.Write([]byte(`{"success":false,"error":{"code":400}}`))
				return
			}
			w.Write([]byte(`{"success":true,"data":{"sid":"abc"}}`))
		case r.PostForm.Get("_sid") != "abc":
			w.Write([]byte(`{"success":false,"error":{"code":119}}`))
		case api == "SYNO.API.Auth":
			w.Write([]byte(`{"success":true}`))
		case synologyAnswers[api] != "":
			w.Write([]byte(`{"success":true,"data":` + synologyAnswers[api] + `}`))
		default:
			w.Write([]byte(`{"success":false,"error":{"code":102}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSynology(t *testing.T) {
	var calls []string
	srv := synologyServer(t, &calls)
	p, err := New(Config{Kind: Synology, URL: srv.URL, Username: "dockarr", Password: "secret", SkipTLSVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if calls[len(calls)-1] != "SYNO.API.Auth.logout" {
		t.Errorf("didn't sign out: %v", calls)
	}
	s := r.System
	if s.Model != "DS920+" || s.Version != "DSM 7.2.2-72806 Update 3" || *s.CPUPct != 11 || *s.CPUTemp != 41 ||
		*s.MemTotal != 4<<30 || *s.MemUsed != 2<<30 || *s.NetRx != 125000 || s.Started == nil {
		t.Errorf("System = %+v", s)
	}
	pool := r.Pools[0]
	if pool.Name != "Volume 1" || pool.Level != "SHR 2" || pool.State != Busy || pool.Status != "Background scrubbing" || *pool.Progress != 37 || pool.Used != 9596093644800 {
		t.Errorf("Pool = %+v", pool)
	}
	if len(r.Disks) != 3 {
		t.Fatalf("Disks = %+v", r.Disks)
	}
	if d := r.Disks[0]; !d.OK || d.Pool != "Volume 1" || d.Model != "HAT5300-8T" || d.Status != "Optimal" || *d.Temp != 36 {
		t.Errorf("Drive 1 = %+v", d)
	}
	if d := r.Disks[1]; d.OK || strings.Join(d.Risks, ", ") != "SMART failing, bad sectors over the limit" {
		t.Errorf("Drive 2 = %+v", d)
	}
	if d := r.Disks[2]; !d.OK || d.Pool != "" || d.Temp != nil || d.Status != "Not initialized" {
		t.Errorf("M.2 Drive 1 = %+v", d)
	}
	got := Problems(r, Limits{WarnPct: 85, FullPct: 95, DiskTemp: 55})
	if len(got) != 1 || got[0].Subject != "NAS disk Drive 2" {
		t.Errorf("Problems = %+v", got)
	}
}

func TestSynologyErrors(t *testing.T) {
	var calls []string
	srv := synologyServer(t, &calls)
	p, _ := New(Config{Kind: Synology, URL: srv.URL, Username: "dockarr", Password: "wrong", SkipTLSVerify: true})
	if _, err := p.Read(context.Background()); !errors.Is(err, ErrAuth) {
		t.Errorf("wrong password: %v", err)
	}
	if _, err := New(Config{Kind: Synology, URL: srv.URL, Username: "dockarr"}); err == nil {
		t.Error("no password: no error")
	}
	if err := synoErr("SYNO.Storage.CGI.Storage", 105); errors.Is(err, ErrAuth) || !strings.Contains(err.Error(), "administrators") {
		t.Errorf("105: %v", err)
	}
	if err := synoErr("SYNO.API.Auth", 403); errors.Is(err, ErrAuth) || !strings.Contains(err.Error(), "two-step") {
		t.Errorf("403: %v", err)
	}
}
