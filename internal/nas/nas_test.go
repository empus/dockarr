package nas

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// unasServer serves the UNAS fixtures (real answers, with identifiers
// replaced) to requests with the right API key.
func unasServer(t *testing.T) *httptest.Server {
	files := map[string]string{
		"/proxy/drive/api/v2/storage":             "testdata/unifi/storage.json",
		"/proxy/drive/api/v2/systems/device-info": "testdata/unifi/device-info.json",
		"/proxy/drive/api/v2/systems/network-io":  "testdata/unifi/network-io.json",
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: dockarr only reads", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Api-Key") != "key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		b, err := os.ReadFile(files[r.URL.Path])
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestUniFi(t *testing.T) {
	srv := unasServer(t)
	p, err := New(Config{Kind: UniFi, URL: srv.URL, APIKey: "key", SkipTLSVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	sys := s.System
	if sys.Name != "UNAS" || sys.Model != "UNAS 2" || sys.Version != "UniFi OS 6.0.20 · Drive 4.6.4" ||
		*sys.CPUPct != 3 || *sys.CPUTemp != 66.5 || *sys.MemTotal != 3964160*1024 || *sys.MemUsed != (3964160-2454272)*1024 ||
		sys.NetRx == nil || sys.Started == nil {
		t.Errorf("System = %+v", sys)
	}
	if len(s.Pools) != 1 {
		t.Fatalf("Pools = %+v", s.Pools)
	}
	pool := s.Pools[0]
	if pool.Name != "Pool 1" || pool.Level != "RAID1" || pool.State != Healthy || pool.Status != "Healthy" ||
		pool.Total != 15992168120320 || pool.Used != 2027131633664 || pool.Progress != nil || *pool.ScrubScheduled {
		t.Errorf("Pool = %+v", pool)
	}
	if len(s.Disks) != 2 {
		t.Fatalf("Disks = %+v", s.Disks)
	}
	d := s.Disks[1]
	if d.Slot != "2" || d.Model != "ST16000VN001-3MG101" || d.Pool != "Pool 1" || !d.OK || d.Status != "Optimal" ||
		*d.Temp != 50 || *d.PowerOnHours != 7977 || *d.BadSectors != 0 || *d.Uncorrectable != 0 || *d.Health != 5 || len(d.Risks) != 0 {
		t.Errorf("Disk = %+v", d)
	}
	if s.AlertsSupported || len(s.Alerts) != 0 {
		t.Errorf("Alerts = %v, %+v", s.AlertsSupported, s.Alerts)
	}
	// The Seagate read error rate is a packed raw value, huge on a healthy disk: no problem.
	if got := Problems(s, Limits{WarnPct: 85, FullPct: 95, DiskTemp: 55}); len(got) != 0 {
		t.Errorf("Problems on a healthy NAS = %+v", got)
	}
}

func TestUniFiErrors(t *testing.T) {
	srv := unasServer(t)
	read := func(cfg Config) error {
		p, err := New(cfg)
		if err != nil {
			return err
		}
		_, err = p.Read(context.Background())
		return err
	}
	if err := read(Config{Kind: UniFi, URL: srv.URL, APIKey: "wrong", SkipTLSVerify: true}); !errors.Is(err, ErrAuth) {
		t.Errorf("wrong key: %v", err)
	}
	if err := read(Config{Kind: UniFi, URL: srv.URL, APIKey: "key"}); err == nil || !strings.Contains(err.Error(), "Skip certificate verification") {
		t.Errorf("self-signed certificate: %v", err)
	}
	if err := read(Config{Kind: UniFi, URL: srv.URL, SkipTLSVerify: true}); err == nil {
		t.Error("no key accepted")
	}

	// Starting up: the web UI or a redirect instead of the API.
	for name, h := range map[string]http.HandlerFunc{
		"html": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html>"))
		},
		"redirect": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/manage", http.StatusFound) },
		"502":      func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) },
	} {
		boot := httptest.NewServer(h)
		if err := read(Config{Kind: UniFi, URL: boot.URL, APIKey: "key"}); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s: %v", name, err)
		}
		boot.Close()
	}
}

func TestBaseURL(t *testing.T) {
	for in, want := range map[string]string{
		"172.16.4.8":             "https://172.16.4.8",
		" nas.local ":            "https://nas.local",
		"https://nas.local:8443": "https://nas.local:8443",
		"http://tower/":          "http://tower",
	} {
		if u, err := BaseURL(in); err != nil || u.String() != want {
			t.Errorf("BaseURL(%q) = %v, %v; want %s", in, u, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://nas", "https://user:pw@nas", "https://nas/api", "https://nas?x=1", "https://"} {
		if _, err := BaseURL(bad); err == nil {
			t.Errorf("BaseURL(%q) accepted", bad)
		}
	}
}

func TestProblems(t *testing.T) {
	five, three, hot, cool := 5, 3, 58, 40
	bad := int64(12)
	s := Reading{
		Pools: []Pool{
			{Name: "Pool 1", State: Degraded, Status: "Repairing", Total: 100, Used: 90},
			{Name: "Pool 2", State: Busy, Status: "Scrubbing", Total: 100, Used: 10},
		},
		Disks: []Disk{
			{Slot: "1", OK: true, Status: "Optimal", Health: &five, Temp: &cool},
			{Slot: "2", OK: false, Status: "Failed", Health: &three, BadSectors: &bad, Temp: &hot},
		},
		Alerts: []Alert{{Level: "critical", Message: "Pool tank is DEGRADED"}, {Level: "warning", Message: "Update available"}, {Level: "info", Message: "Scrub done"}},
	}
	got := Problems(s, Limits{WarnPct: 85, FullPct: 95, DiskTemp: 55, Forward: "critical"})
	want := []Problem{
		{"NAS pool 1", "Repairing: the pool is working without full redundancy until this finishes, so another disk failure would lose data. Over 85% full."},
		{"NAS disk 2", "Its state is failed. The NAS rates its health 3 of 5. 12 bad sectors. Hotter than 55 °C."},
		{AlertsSubject, "Pool tank is DEGRADED"},
	}
	if len(got) != len(want) {
		t.Fatalf("Problems = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Problems[%d] = %+v\nwant %+v", i, got[i], want[i])
		}
	}
	if got := Problems(s, Limits{Forward: "warning"}); len(got) != 4 {
		t.Errorf("forwarding warnings: %+v", got)
	}
	if got := Problems(s, Limits{Forward: "off"}); len(got) != 2 {
		t.Errorf("forwarding off: %+v", got)
	}
}
