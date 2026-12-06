package stack

import (
	"context"
	"io"
	"slices"
	"testing"
)

// Replacing the VPN container must replace the torrent client that shares
// its network too, or the client is left on the old one with no network.
func TestSharersFollowTheirNetwork(t *testing.T) {
	ctx := context.Background()
	m, runner, _ := setup(t)
	if err := m.UpdateService(ctx, "vpn", nil, map[string]string{"key": "s3cret"}); err != nil {
		t.Fatal(err)
	}
	if err := apply(t, m); err != nil {
		t.Fatal(err)
	}
	if !m.HasSharers("vpn") || m.HasSharers("torrent") {
		t.Fatal("HasSharers: torrent shares vpn's network, nothing shares torrent's")
	}
	if err := m.UpdateService(ctx, "vpn", nil, map[string]string{"countries": "Netherlands"}); err != nil {
		t.Fatal(err)
	}
	if err := apply(t, m, "vpn"); err != nil {
		t.Fatal(err)
	}
	last := func() []string { return runner.calls[len(runner.calls)-1] }
	if got := last(); !slices.Equal(got, []string{"up", "--detach", "--pull", "missing", "vpn", "torrent"}) {
		t.Fatalf("apply vpn: compose call = %q", got)
	}

	run, err := m.PrepareUpdate("vpn")
	if err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := last(); !slices.Equal(got, []string{"up", "--detach", "vpn", "torrent"}) {
		t.Fatalf("update vpn: compose call = %q", got)
	}

	if err := m.Recreate(ctx, io.Discard, "vpn"); err != nil {
		t.Fatal(err)
	}
	if got := last(); !slices.Equal(got, []string{"up", "--detach", "--no-deps", "--force-recreate", "vpn", "torrent"}) {
		t.Fatalf("recreate vpn: compose call = %q", got)
	}
	if err := m.Recreate(ctx, io.Discard, "torrent"); err != nil {
		t.Fatal(err)
	}
	if got := last(); !slices.Equal(got, []string{"up", "--detach", "--no-deps", "--force-recreate", "torrent"}) {
		t.Fatalf("recreate torrent: compose call = %q", got)
	}
}
