// Package wiring connects the stack's apps to each other through their own
// APIs after they're deployed: logins, download clients, root folders,
// indexer sync and safe file handling. Every step is idempotent: it adds or
// updates only what dockarr manages and never deletes anything in the apps.
package wiring

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/stack"
)

// Network is the stack's compose network. Its apps reach each other by
// service name on it, e.g. http://sonarr:8989.
const Network = stack.Project + "_default"

// Join connects dockarr's own container to the stack's network, so dockarr
// can reach apps by name without their host ports. It changes nothing in
// the stack. It reports false when dockarr isn't in a container (natively on
// a Mac) or the network doesn't exist yet (the stack was never applied).
func Join(ctx context.Context, d host.Docker) bool {
	if _, err := os.Stat("/.dockerenv"); err != nil {
		return false
	}
	self, err := os.Hostname() // the container ID, unless a hostname was set
	if err != nil {
		return false
	}
	_, err = d.Run(ctx, nil, "network", "connect", Network, self)
	return err == nil || strings.Contains(err.Error(), "already exists")
}

// url is how the stack's apps reach an app's web UI, e.g.
// http://sonarr:8989, or http://gluetun:8080 for qBittorrent inside the VPN.
func (r *run) url(id string) string {
	mf, _ := r.Stack.Catalog().Get(id)
	return stack.InternalURL(mf, r.cfg)
}

// locate returns the base URL dockarr uses for an app's web port, by name
// on the stack network when dockarr joined it, else through its published
// host port. An app routed through the VPN lives in gluetun's network
// namespace, so on the network it's reached at gluetun's name.
func (r *run) locate(id string) (string, error) {
	mf, ok := r.Stack.Catalog().Get(id)
	if !ok || mf.WebPort == 0 {
		return "", fmt.Errorf("%s has no web port", id)
	}
	if r.joined {
		return r.url(id), nil
	}
	for _, p := range mf.Ports {
		if p.Container == mf.WebPort {
			return "http://" + r.HostAddr + ":" + r.cfg.Services[id].Values[catalog.PortKey(p)], nil
		}
	}
	return "", fmt.Errorf("%s doesn't publish its web port, and dockarr isn't on the stack network", id)
}

// HostAddr is how dockarr reaches published ports when it isn't on the stack
// network: the Docker host from inside dockarr's container (deploy/compose.yaml
// maps host.docker.internal to it), or localhost when dockarr runs natively.
func HostAddr() string {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return "host.docker.internal"
	}
	return "localhost"
}

// api calls one app's JSON API with its key.
type api struct {
	http   *http.Client
	base   string // e.g. http://sonarr:8989/api/v3
	header string // e.g. X-Api-Key
	key    string
}

// statusError is a non-2xx answer.
type statusError struct {
	code int
	body string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.code, strings.TrimSpace(e.body))
}

func (a api) do(ctx context.Context, method, path string, body io.Reader, contentType string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, body)
	if err != nil {
		return err
	}
	if a.key != "" {
		req.Header.Set(a.header, a.key)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<20)) // a large library's movie list is tens of MB
	if err != nil {
		return err
	}
	if res.StatusCode/100 != 2 {
		return &statusError{res.StatusCode, firstMessage(raw)}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (a api) get(ctx context.Context, path string, out any) error {
	return a.do(ctx, http.MethodGet, path, nil, "", out)
}

// send PUTs or POSTs v as JSON.
func (a api) send(ctx context.Context, method, path string, v any) error {
	return a.exchange(ctx, method, path, v, nil)
}

// exchange sends v as JSON and decodes the answer into out.
func (a api) exchange(ctx context.Context, method, path string, v, out any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return a.do(ctx, method, path, bytes.NewReader(b), "application/json", out)
}

// firstMessage pulls a readable message out of an *arr validation error
// (a list of {propertyName, errorMessage}), a Django REST error ({detail},
// {error} or {field: [messages]}), or returns the body.
func firstMessage(raw []byte) string {
	var errs []struct{ PropertyName, ErrorMessage string }
	if json.Unmarshal(raw, &errs) == nil && len(errs) > 0 {
		if errs[0].PropertyName == "" {
			return errs[0].ErrorMessage
		}
		return errs[0].PropertyName + ": " + errs[0].ErrorMessage
	}
	var one struct{ Message string }
	if json.Unmarshal(raw, &one) == nil && one.Message != "" {
		return one.Message
	}
	if m := restMessage(raw); m != "" {
		return m
	}
	if len(raw) > 300 {
		raw = raw[:300]
	}
	return string(raw)
}

// unauthorized reports whether an app refused dockarr's API key.
func unauthorized(err error) bool {
	var se *statusError
	return errors.As(err, &se) && se.code == http.StatusUnauthorized
}

func restMessage(raw []byte) string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	for _, k := range []string{"detail", "error"} {
		var m string
		if json.Unmarshal(obj[k], &m) == nil && m != "" {
			return m
		}
	}
	for _, k := range slices.Sorted(maps.Keys(obj)) {
		var list []string
		if json.Unmarshal(obj[k], &list) == nil && len(list) > 0 {
			if k == "non_field_errors" {
				return list[0]
			}
			return strings.ReplaceAll(k, "_", " ") + ": " + list[0]
		}
	}
	return ""
}
