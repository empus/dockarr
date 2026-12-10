// Package tautulli reads Plex statistics from Tautulli's API (v2) and turns
// its play history into the charts on dockarr's Statistics page.
package tautulli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/safehttp"
)

// Client calls Tautulli's API, caching answers briefly so several charts
// and viewers share one request.
type Client struct {
	HTTP *http.Client
	// Locate returns Tautulli's base URL and its API key.
	Locate func(ctx context.Context) (base, key string, err error)

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	until time.Time
	data  json.RawMessage
}

// New returns a client that finds Tautulli with locate.
func New(locate func(ctx context.Context) (string, string, error)) *Client {
	return &Client{HTTP: safehttp.Client(60 * time.Second), Locate: locate, cache: map[string]cached{}}
}

// ErrNoKey means dockarr hasn't given Tautulli its API key yet.
var ErrNoKey = errors.New("Tautulli has no API key yet: apply the pending change to Tautulli on the Stack page")

// Call runs one API command and decodes its data into out. Answers are
// reused for ttl (none when zero).
func (c *Client) Call(ctx context.Context, cmd string, q url.Values, ttl time.Duration, out any) error {
	q = clone(q)
	q.Set("cmd", cmd)
	base, key, err := c.locate(ctx) // first, so a cached answer isn't served once Tautulli is off
	if err != nil {
		return err
	}
	id := q.Encode()
	if data, ok := c.cached(id); ok {
		return json.Unmarshal(data, out)
	}
	res, err := c.get(ctx, base, key, q)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return fmt.Errorf("tautulli %s: %w", cmd, err)
	}
	var env struct {
		Response struct {
			Result  string          `json:"result"`
			Message *string         `json:"message"`
			Data    json.RawMessage `json:"data"`
		} `json:"response"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("tautulli %s: HTTP %d, unexpected answer", cmd, res.StatusCode)
	}
	if r := env.Response; r.Result != "success" {
		msg := "failed"
		if r.Message != nil {
			msg = *r.Message
		}
		if strings.Contains(strings.ToLower(msg), "apikey") {
			msg = "it refused dockarr's API key: apply the pending change to Tautulli on the Stack page"
		}
		return fmt.Errorf("tautulli %s: %s", cmd, msg)
	}
	if ttl > 0 {
		c.store(id, env.Response.Data, ttl)
	}
	return json.Unmarshal(env.Response.Data, out)
}

// Image returns a Plex image through Tautulli, which holds the Plex token,
// resized as asked.
func (c *Client) Image(ctx context.Context, q url.Values) ([]byte, string, error) {
	q = clone(q)
	q.Set("cmd", "pms_image_proxy")
	base, key, err := c.locate(ctx)
	if err != nil {
		return nil, "", err
	}
	res, err := c.get(ctx, base, key, q)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	kind := res.Header.Get("Content-Type")
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(kind, "image/") {
		return nil, "", fmt.Errorf("tautulli image: HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	return data, kind, err
}

// locate finds Tautulli, which needs the API key dockarr gave it.
func (c *Client) locate(ctx context.Context) (base, key string, err error) {
	base, key, err = c.Locate(ctx)
	if err == nil && key == "" {
		err = ErrNoKey
	}
	return base, key, err
}

func (c *Client) get(ctx context.Context, base, key string, q url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v2?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Api-Key", key)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("reach Tautulli: %w", err)
	}
	return res, nil
}

func (c *Client) cached(id string) (json.RawMessage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.cache[id]
	return e.data, ok && time.Now().Before(e.until)
}

func (c *Client) store(id string, data json.RawMessage, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for k, e := range c.cache {
		if now.After(e.until) {
			delete(c.cache, k)
		}
	}
	c.cache[id] = cached{now.Add(ttl), data}
}

func clone(q url.Values) url.Values {
	out := url.Values{}
	for k, v := range q {
		out[k] = append([]string(nil), v...)
	}
	return out
}
