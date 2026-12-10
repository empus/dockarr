package wiring

import (
	"context"
	"errors"
	"net"
	"net/url"
)

// GluetunProxy is the address and login of gluetun's HTTP proxy, which
// dockarr's IRC bots can connect through, or why they can't.
func (w *Wirer) GluetunProxy(ctx context.Context) (addr, user, pass string, err error) {
	r, err := w.start(ctx, nil)
	if err != nil {
		return "", "", "", err
	}
	switch {
	case !r.enabled("gluetun"):
		return "", "", "", errors.New("the VPN (Gluetun) isn't set up")
	case r.cfg.Services["gluetun"].Values["http_proxy"] != "true":
		return "", "", "", errors.New("turn on Gluetun's Proxy for IRC bots in Settings, then apply the stack")
	case !r.joined:
		return "", "", "", errors.New("dockarr isn't on the stack's network, so it can't reach Gluetun's proxy")
	}
	u, err := url.Parse(r.url("gluetun"))
	if err != nil || u.Hostname() == "" {
		return "", "", "", errors.New("can't tell Gluetun's address on the stack's network")
	}
	return net.JoinHostPort(u.Hostname(), "8888"), "dockarr", r.cfg.Services["gluetun"].Values["http_proxy_password"], nil
}
