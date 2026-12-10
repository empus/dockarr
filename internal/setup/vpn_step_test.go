package setup

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestVPNStatus(t *testing.T) {
	answers := map[string]string{
		"/v1/vpn/status":  `{"status":"running"}`,
		"/v1/publicip/ip": `{"public_ip":"203.0.113.7","country":"Switzerland","city":"Zurich"}`,
		"/v1/portforward": `{"port":51820}`,
	}
	deployed := true
	s := newService(t, &fakeDocker{other: func(args []string) (string, error) {
		switch args[0] {
		case "inspect":
			if !deployed {
				return "", errors.New("no such container")
			}
			return "running healthy", nil
		case "exec":
			url := args[len(args)-1]
			return answers[strings.TrimPrefix(url, "http://127.0.0.1:8000")], nil
		}
		return "", errors.New("unexpected docker call")
	}})

	got := s.VPN(context.Background())
	want := VPNStatus{Container: "running healthy", Tunnel: "running", ExitIP: "203.0.113.7", Location: "Zurich, Switzerland", Port: 51820,
		Provider: "WireGuard to ProtonVPN", Forwarding: "native"}
	if got != want {
		t.Fatalf("VPN() = %+v, want %+v", got, want)
	}

	deployed = false
	if got := s.VPN(context.Background()); got != (VPNStatus{Container: "not deployed"}) {
		t.Fatalf("not deployed: VPN() = %+v", got)
	}
}

// SyncQbit waits for the forwarded port, then binds qBittorrent to the
// tunnel with that port, undoing gluetun's "tunnel down" settings (lo, 0).
func TestSyncQbit(t *testing.T) {
	var posted string
	s := newService(t, &fakeDocker{other: func(args []string) (string, error) {
		switch args[0] {
		case "inspect":
			return "running", nil
		case "exec":
			url := args[len(args)-1]
			switch {
			case strings.HasSuffix(url, "/v1/portforward"):
				return `{"port":61467}`, nil
			case strings.HasSuffix(url, "/app/version"):
				return "v5.1.0", nil
			case strings.HasSuffix(url, "/app/setPreferences"):
				for _, a := range args {
					if v, ok := strings.CutPrefix(a, "--post-data=json="); ok {
						posted = v
					}
				}
				return "", nil
			}
		}
		return "", errors.New("unexpected docker call")
	}})
	if err := s.SyncQbit(context.Background(), io.Discard); err != nil {
		t.Fatal(err)
	}
	want := `{"current_network_interface":"tun0","random_port":false,"upnp":false,"queueing_enabled":true,"max_active_downloads":3,"listen_port":61467}`
	if posted != want {
		t.Fatalf("posted %s, want %s", posted, want)
	}
	ctx := context.Background()
	// Off the VPN: any interface, on the port published for incoming peers.
	s.stack.UpdateService(ctx, qbit, nil, map[string]string{"vpn": "false", "port_6881": "51413"})
	if err := s.SyncQbit(ctx, io.Discard); err != nil {
		t.Fatal(err)
	}
	if want := `{"current_network_interface":"","random_port":false,"upnp":false,"queueing_enabled":true,"max_active_downloads":3,"listen_port":51413}`; posted != want {
		t.Fatalf("off the VPN, posted %s, want %s", posted, want)
	}
	if unsent, err := s.Unsent(ctx); err != nil || unsent {
		t.Fatalf("Unsent right after syncing = %v, %v", unsent, err)
	}
	if err := s.stack.UpdateService(ctx, "qbittorrent", nil, map[string]string{"max_active_downloads": "5"}); err != nil {
		t.Fatal(err)
	}
	if unsent, err := s.Unsent(ctx); err != nil || !unsent {
		t.Fatalf("Unsent after a changed setting = %v, %v", unsent, err)
	}
	if !TouchesQbit([]string{"gluetun"}) || !TouchesQbit(nil) || TouchesQbit([]string{"sonarr"}) {
		t.Fatal("TouchesQbit: gluetun, qbittorrent and a full apply restart qBittorrent; sonarr doesn't")
	}
}

// An install set up before dockarr noted what it sent the apps counts as
// unsent, so Stack offers Connect apps; one still being set up doesn't.
func TestUnsentWithoutANote(t *testing.T) {
	s := newService(t, &fakeDocker{})
	ctx := context.Background()
	if unsent, err := s.Unsent(ctx); err != nil || unsent {
		t.Fatalf("during setup, Unsent = %v, %v", unsent, err)
	}
	if err := s.saveStored(ctx, doneKey("apps"), "true"); err != nil {
		t.Fatal(err)
	}
	if unsent, err := s.Unsent(ctx); err != nil || !unsent {
		t.Fatalf("after setup with no note, Unsent = %v, %v", unsent, err)
	}
}
