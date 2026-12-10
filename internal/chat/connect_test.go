package chat

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/irc"
)

// A bot that connects through the VPN while Gluetun's proxy isn't usable
// still runs: each try fails with the reason, which the status and the raw
// log show.
func TestGluetunProxyFailureShows(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := New(Deps{System: &fakeSystem{proxyErr: errors.New("dockarr isn't on the stack's network")}})
	cfg := DefaultConfig()
	cfg.Servers = []ServerConfig{{Host: "irc.test", Port: 6667}}
	cfg.ConnectVia = "gluetun"
	b := newBot(m, 1, "vpn", true, cfg, map[string]string{})
	b.start(ctx)
	defer b.stop()
	c := b.irc()
	want := "connect to irc.test:6667: through the VPN: dockarr isn't on the stack's network"
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if c.Status().LastError == want && hasNote(c, "disconnected: "+want) && hasNote(c, "connecting to irc.test:6667 through gluetun") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("status error %q, raw log %+v", c.Status().LastError, c.RawLog())
}

func hasNote(c *irc.Client, line string) bool {
	return slices.ContainsFunc(c.RawLog(), func(l irc.RawLine) bool { return l.Note && l.Line == line })
}

// Reconnecting a bot that's turned on but not running starts it; a bot
// that's turned off says so.
func TestReconnectStartsAStoppedBot(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := New(Deps{System: &fakeSystem{}})
	m.dial = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("no network") }
	cfg := DefaultConfig()
	cfg.Servers = []ServerConfig{{Host: "irc.test", Port: 6667}}
	on := newBot(m, 1, "on", true, cfg, map[string]string{})
	off := newBot(m, 2, "off", false, cfg, map[string]string{})
	m.mu.Lock()
	m.ctx, m.bots[1], m.bots[2] = ctx, on, off
	m.mu.Unlock()

	if err := m.Reconnect(2); err == nil || !strings.Contains(err.Error(), "turned off") {
		t.Fatalf("turned-off bot: %v", err)
	}
	if err := m.Reconnect(1); err != nil {
		t.Fatal(err)
	}
	c := on.irc()
	if c == nil {
		t.Fatal("the bot didn't start")
	}
	defer on.stop()
	for range 150 {
		if hasNote(c, "connecting to irc.test:6667") && hasNote(c, "disconnected: connect to irc.test:6667: no network") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("raw log: %+v", c.RawLog())
}
