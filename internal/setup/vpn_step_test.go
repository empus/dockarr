package setup

import (
	"context"
	"errors"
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
	want := VPNStatus{Container: "running healthy", Tunnel: "running", ExitIP: "203.0.113.7", Location: "Zurich, Switzerland", Port: 51820}
	if got != want {
		t.Fatalf("VPN() = %+v, want %+v", got, want)
	}

	deployed = false
	if got := s.VPN(context.Background()); got != (VPNStatus{Container: "not deployed"}) {
		t.Fatalf("not deployed: VPN() = %+v", got)
	}
}
