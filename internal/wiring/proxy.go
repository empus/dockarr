package wiring

import (
	"context"
	"errors"
	"net"
	"net/url"

	"github.com/empus/dockarr/internal/host"
)

// ProxyPort is where gluetun's HTTP proxy listens, inside the stack only.
const ProxyPort = "8888"

// GluetunProxy is how dockarr's IRC bots reach gluetun's HTTP proxy, and its
// login, or why they can't. On the stack's network that's gluetun's name;
// otherwise (dockarr running natively, as on a Mac or in development) it's
// nc inside gluetun's container through docker exec, since the proxy is
// never published.
func (w *Wirer) GluetunProxy(ctx context.Context) (open func(context.Context) (net.Conn, error), user, pass string, err error) {
	r, err := w.start(ctx, nil)
	if err != nil {
		return nil, "", "", err
	}
	switch {
	case !r.enabled("gluetun"):
		return nil, "", "", errors.New("the VPN (Gluetun) isn't set up")
	case r.cfg.Services["gluetun"].Values["http_proxy"] != "true":
		return nil, "", "", errors.New("turn on Gluetun's Proxy for IRC Bots, then apply Gluetun")
	}
	user, pass = "dockarr", r.cfg.Services["gluetun"].Values["http_proxy_password"]
	if r.joined {
		u, err := url.Parse(r.url("gluetun"))
		if err != nil || u.Hostname() == "" {
			return nil, "", "", errors.New("can't tell Gluetun's address on the stack's network")
		}
		addr := net.JoinHostPort(u.Hostname(), ProxyPort)
		return func(ctx context.Context) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", addr)
		}, user, pass, nil
	}
	ex, ok := w.Docker.(host.ConnDocker)
	if !ok {
		return nil, "", "", errors.New("dockarr isn't on the stack's network, so it can't reach Gluetun's proxy")
	}
	if !r.running(ctx, "gluetun") {
		return nil, "", "", errors.New("Gluetun isn't running")
	}
	return func(ctx context.Context) (net.Conn, error) {
		// nc says nothing when the port is closed, so ask first.
		if _, err := host.Exec(ctx, w.Docker, nil, w.Stack.Container("gluetun"), "nc", "-z", "127.0.0.1", ProxyPort); err != nil {
			return nil, errors.New("Gluetun's proxy isn't running: apply Gluetun after turning it on")
		}
		c, err := ex.ExecConn(ctx, w.Stack.Container("gluetun"), "nc", "127.0.0.1", ProxyPort)
		if err != nil {
			return nil, errors.New("can't reach Gluetun's proxy through docker exec: " + err.Error())
		}
		return c, nil
	}, user, pass, nil
}
