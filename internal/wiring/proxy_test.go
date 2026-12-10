package wiring

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
)

// execDocker can also open connections through docker exec; down says the
// proxy port isn't listening.
type execDocker struct {
	recDocker
	down bool
}

func (d *execDocker) Run(ctx context.Context, w io.Writer, args ...string) (string, error) {
	out, err := d.recDocker.Run(ctx, w, args...)
	if d.down && args[0] == "exec" && strings.Contains(strings.Join(args, " "), "nc -z") {
		return "", errors.New("exit status 1")
	}
	return out, err
}

func (d *execDocker) ExecConn(_ context.Context, container string, cmd ...string) (net.Conn, error) {
	d.mu.Lock()
	d.runs = append(d.runs, "execconn "+container+" "+strings.Join(cmd, " "))
	d.mu.Unlock()
	a, b := net.Pipe()
	b.Close()
	return a, nil
}

// Off the stack's network (dockarr running natively), the bots reach
// gluetun's unpublished proxy with nc inside its container, once it's on
// and listening.
func TestGluetunProxyRoutes(t *testing.T) {
	ctx := context.Background()
	d := &execDocker{}
	w, stk, _ := newTestWirer(t, &d.recDocker)
	w.Docker = d
	on, off := true, false

	if err := stk.UpdateService(ctx, "gluetun", &off, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := w.GluetunProxy(ctx); err == nil || !strings.Contains(err.Error(), "isn't set up") {
		t.Fatalf("gluetun off: %v", err)
	}
	if err := stk.UpdateService(ctx, "gluetun", &on, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := w.GluetunProxy(ctx); err == nil || !strings.Contains(err.Error(), "Proxy for IRC Bots") {
		t.Fatalf("proxy off: %v", err)
	}
	if err := stk.UpdateService(ctx, "gluetun", nil, map[string]string{"http_proxy": "true"}); err != nil {
		t.Fatal(err)
	}
	open, user, pass, err := w.GluetunProxy(ctx)
	if err != nil || user != "dockarr" || pass == "" {
		t.Fatalf("proxy on: user %q, password set %v, err %v", user, pass != "", err)
	}
	c, err := open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if runs := strings.Join(d.runs, "\n"); !strings.Contains(runs, "exec gluetun nc -z 127.0.0.1 8888") ||
		!strings.Contains(runs, "execconn gluetun nc 127.0.0.1 8888") {
		t.Fatalf("docker calls:\n%s", runs)
	}

	d.down = true
	if _, err := open(ctx); err == nil || !strings.Contains(err.Error(), "apply Gluetun") {
		t.Fatalf("proxy not listening: %v", err)
	}

	// A Docker that can't open connections leaves no way in.
	w.Docker = &d.recDocker
	if _, _, _, err := w.GluetunProxy(ctx); err == nil || !strings.Contains(err.Error(), "isn't on the stack's network") {
		t.Fatalf("no exec: %v", err)
	}
}
