package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/empus/dockarr/internal/cloudflare"
)

// fakeCloudflare is one zone and its records, and the account's tunnels.
type fakeCloudflare struct {
	mu                 sync.Mutex
	records            []cloudflare.Record
	tunnels            []cloudflare.Tunnel
	ingress            string
	noTunnelPermission bool
}

func (f *fakeCloudflare) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer cftoken" {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"success":false,"errors":[{"message":"Authentication error"}]}`)
		return
	}
	ok := func(v any) { json.NewEncoder(w).Encode(map[string]any{"success": true, "result": v}) }
	var rec cloudflare.Record
	switch p := r.URL.Path; {
	case p == "/zones" && r.URL.Query().Get("name") == "example.com":
		ok([]map[string]any{{"id": "z1", "name": "example.com", "account": map[string]string{"id": "a1", "name": "Home"}}})
	case p == "/zones":
		ok([]any{})
	case p == "/zones/z1/dns_records" && r.Method == http.MethodGet:
		var out []cloudflare.Record
		for _, x := range f.records {
			if x.Name == r.URL.Query().Get("name.exact") {
				out = append(out, x)
			}
		}
		ok(out)
	case p == "/zones/z1/dns_records" && r.Method == http.MethodPost:
		json.NewDecoder(r.Body).Decode(&rec)
		rec.ID = fmt.Sprint("r", len(f.records))
		f.records = append(f.records, rec)
		ok(rec)
	case strings.HasPrefix(p, "/zones/z1/dns_records/") && r.Method == http.MethodPatch:
		json.NewDecoder(r.Body).Decode(&rec)
		for i := range f.records {
			if f.records[i].ID == strings.TrimPrefix(p, "/zones/z1/dns_records/") {
				rec.ID = f.records[i].ID
				f.records[i] = rec
			}
		}
		ok(rec)
	case strings.HasPrefix(p, "/accounts/a1/cfd_tunnel") && f.noTunnelPermission:
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"success":false,"errors":[{"message":"Authentication error"}]}`)
	case strings.HasPrefix(p, "/zones/z1/dns_records/") && r.Method == http.MethodDelete:
		f.records = slices.DeleteFunc(f.records, func(x cloudflare.Record) bool { return x.ID == strings.TrimPrefix(p, "/zones/z1/dns_records/") })
		ok(nil)
	case p == "/accounts/a1/cfd_tunnel" && r.Method == http.MethodGet:
		ok(f.tunnels)
	case p == "/accounts/a1/cfd_tunnel" && r.Method == http.MethodPost:
		f.tunnels = append(f.tunnels, cloudflare.Tunnel{ID: "t1", Name: "dockarr", Status: "inactive"})
		ok(f.tunnels[0])
	case p == "/accounts/a1/cfd_tunnel/t1/configurations":
		var b strings.Builder
		io.Copy(&b, r.Body)
		f.ingress = b.String()
		ok(nil)
	case p == "/accounts/a1/cfd_tunnel/t1/token":
		ok("tunneltoken")
	default:
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintf(w, `{"success":false,"errors":[{"message":"no route %s"}]}`, p)
	}
}

func (f *fakeCloudflare) record(name string) cloudflare.Record {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.records {
		if r.Name == name {
			return r
		}
	}
	return cloudflare.Record{}
}

// Set up names points each LAN app's name at this server, updates
// dockarr's own stale records and leaves anyone else's alone; Set up public
// access points Seerr's names at the tunnel.
func TestSetupDomain(t *testing.T) {
	d := &fakeDocker{
		shell: func(string) (string, error) { return "192.168.1.50\n", nil },
		other: func(args []string) (string, error) { return "running", nil },
	}
	s := newService(t, d)
	cf := &fakeCloudflare{records: []cloudflare.Record{
		{ID: "old", Type: "A", Name: "sonarr.example.com", Content: "192.168.1.2", Comment: managedBy},
		{ID: "mine", Type: "A", Name: "radarr.example.com", Content: "10.0.0.9"},
		{ID: "mine6", Type: "AAAA", Name: "radarr.example.com", Content: "fd00::9"},
		{ID: "txt", Type: "TXT", Name: "radarr.example.com", Content: "keep me"},
	}}
	srv := httptest.NewServer(cf)
	defer srv.Close()
	s.CloudflareAPI = srv.URL
	ctx := context.Background()
	s.stack.UpdateGlobal(ctx, map[string]string{"domain": "example.com", "cloudflare_api_token": "cftoken"})

	if err := run(t, s, "domain", "tunnel", Input{}); err == nil {
		t.Error("set up public access with the tunnel off")
	}
	on := true
	s.stack.UpdateService(ctx, "cloudflared", &on, nil)
	if err := run(t, s, "domain", "connect", Input{}); err != nil {
		t.Fatal(err)
	}
	if r := cf.record("sonarr.example.com"); r.Content != "192.168.1.50" || r.Type != "A" || r.Proxied {
		t.Errorf("sonarr = %+v", r)
	}
	if r := cf.record("radarr.example.com"); r.Content != "10.0.0.9" {
		t.Errorf("changed a record dockarr didn't create: %+v", r)
	}
	if r := cf.record("seerr.example.com"); r.Type != "" || cf.ingress != "" {
		t.Errorf("set up names touched the public names: seerr %+v, ingress %s", r, cf.ingress)
	}
	if c := checks(t, s, "domain")["tunnel"]; c.Status != Fail || c.Fix != "tunnel" {
		t.Errorf("tunnel check before it's set up = %+v", c)
	}

	if err := run(t, s, "domain", "tunnel", Input{}); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"seerr.example.com", "request.example.com"} {
		if r := cf.record(h); r.Type != "CNAME" || r.Content != "t1.cfargotunnel.com" || !r.Proxied {
			t.Errorf("%s = %+v", h, r)
		}
	}
	if want := `{"config":{"ingress":[{"hostname":"seerr.example.com","service":"http://seerr:5055"},{"hostname":"request.example.com","service":"http://seerr:5055"},{"service":"http_status:404"}]}}`; strings.TrimSpace(cf.ingress) != want {
		t.Errorf("ingress = %s", cf.ingress)
	}
	cfg, _ := s.stack.Config(ctx)
	if cfg.Global["lan_ip"] != "192.168.1.50" || cfg.Services["cloudflared"].Values["tunnel_token"] != "tunneltoken" {
		t.Errorf("lan_ip %q, tunnel token %q", cfg.Global["lan_ip"], cfg.Services["cloudflared"].Values["tunnel_token"])
	}
	c := checks(t, s, "domain")
	if c["dns"].Status != Warn || !strings.Contains(c["dns"].Detail, "radarr.example.com has A 10.0.0.9, AAAA fd00::9, which dockarr didn't create") {
		t.Errorf("dns check = %+v", c["dns"])
	}
	if c["tunnel"].Status != Fail || c["cloudflare"].Status != OK || c["public"].Status != OK {
		t.Errorf("tunnel %+v, public %+v, cloudflare %+v", c["tunnel"], c["public"], c["cloudflare"])
	}
	if st, _ := s.TunnelStatus(ctx); !st.Enabled || st.Status != "inactive" || len(st.URLs) != 2 || st.URLs[1] != "https://request.example.com" {
		t.Errorf("tunnel status = %+v", st)
	}

	// Replacing, when asked: the A record changes, the AAAA one in the way
	// goes, and the TXT record stays.
	if err := run(t, s, "domain", "connect", Input{Replace: []string{"radarr.example.com"}}); err != nil {
		t.Fatal(err)
	}
	var radarr []string
	for _, r := range cf.records {
		if r.Name == "radarr.example.com" {
			radarr = append(radarr, describe(r)+" "+r.Comment)
		}
	}
	if strings.Join(radarr, ", ") != "A 192.168.1.50 managed by dockarr, TXT keep me " {
		t.Errorf("radarr records = %q", radarr)
	}
	for _, x := range [][2]string{{"connect", "elsewhere.example.org"}, {"connect", "seerr.example.com"}, {"tunnel", "radarr.example.com"}} {
		if err := run(t, s, "domain", x[0], Input{Replace: []string{x[1]}}); err == nil {
			t.Errorf("%s replaced %s, which isn't one of its names", x[0], x[1])
		}
	}

	// A token without the tunnel permission says so, and still sets up the
	// LAN names.
	cf.noTunnelPermission = true
	if err := run(t, s, "domain", "tunnel", Input{}); !errors.Is(err, errTunnelDenied) {
		t.Errorf("tunnel without the permission: %v", err)
	}
	cf.records = slices.DeleteFunc(cf.records, func(r cloudflare.Record) bool { return r.Name == "sonarr.example.com" })
	if err := run(t, s, "domain", "connect", Input{}); err != nil || cf.record("sonarr.example.com").Content != "192.168.1.50" {
		t.Errorf("err %v, sonarr %+v", err, cf.record("sonarr.example.com"))
	}
	if c := checks(t, s, "domain")["tunnel"]; c.Status != Fail || !strings.Contains(c.Detail, "Argo Tunnel (Legacy) → Edit") {
		t.Errorf("tunnel check = %+v", c)
	}
	cf.noTunnelPermission = false

	// Turning public access off: cloudflared still publishes Seerr until
	// Stop public access removes it and points Seerr's names at this server.
	off := false
	s.stack.UpdateService(ctx, "cloudflared", &off, nil)
	run(t, s, "domain", "check", Input{})
	if c := checks(t, s, "domain")["tunnel"]; c.Status != Fail || c.Fix != "tunnel" {
		t.Errorf("tunnel check with cloudflared still deployed = %+v", c)
	}
	if err := run(t, s, "domain", "tunnel", Input{}); err != nil {
		t.Fatal(err)
	}
	if r := cf.record("request.example.com"); r.Type != "A" || r.Content != "192.168.1.50" {
		t.Errorf("request = %+v", r)
	}
	if _, ok := checks(t, s, "domain")["tunnel"]; ok {
		t.Error("a tunnel check with public access off and stopped")
	}
	if err := run(t, s, "domain", "tunnel", Input{}); err == nil {
		t.Error("stopped public access twice")
	}

	s.stack.UpdateGlobal(ctx, map[string]string{"cloudflare_api_token": "wrong"})
	if err := run(t, s, "domain", "check", Input{}); err != nil {
		t.Fatal(err)
	}
	if c := checks(t, s, "domain")["cloudflare"]; c.Status != Fail || !strings.Contains(c.Detail, "Authentication error") {
		t.Errorf("bad token check = %+v", c)
	}
}
