// Package cloudflare is the small part of Cloudflare's API dockarr uses: find
// the zone of the domain, keep the apps' DNS records, and create the tunnel
// that publishes Seerr.
package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// API is Cloudflare's API base URL.
const API = "https://api.cloudflare.com/client/v4"

// Client calls the API with one token.
type Client struct {
	HTTP  *http.Client
	Base  string // API, or a test server
	Token string
}

// Error is a failed API call, with Cloudflare's own message.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("Cloudflare: %s (HTTP %d)", e.Message, e.Status) }

// Denied reports whether Cloudflare refused the token or its permissions.
func Denied(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden)
}

// Zone is a domain on the account.
type Zone struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Account struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"account"`
}

// Record is a DNS record.
type Record struct {
	ID      string `json:"id,omitempty"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
	TTL     int    `json:"ttl,omitempty"`
	Comment string `json:"comment,omitempty"`
}

// Tunnel is a remotely managed Cloudflare tunnel.
type Tunnel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status" doc:"inactive, degraded, healthy or down"`
}

// Ingress is one rule of a tunnel: requests for Hostname go to Service.
type Ingress struct {
	Hostname string `json:"hostname,omitempty"`
	Service  string `json:"service"`
}

func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("reach Cloudflare: %w", err)
	}
	defer res.Body.Close()
	var env struct {
		Success bool `json:"success"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&env); err != nil || !env.Success {
		msg := http.StatusText(res.StatusCode)
		if len(env.Errors) > 0 {
			msg = env.Errors[0].Message
		}
		return &Error{res.StatusCode, msg}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(env.Result, out)
}

// Zone finds the zone a domain belongs to, e.g. example.com for
// media.example.com.
func (c *Client) Zone(ctx context.Context, domain string) (Zone, error) {
	for name := domain; strings.Contains(name, "."); name = name[strings.Index(name, ".")+1:] {
		var zones []Zone
		if err := c.call(ctx, http.MethodGet, "/zones?name="+url.QueryEscape(name), nil, &zones); err != nil {
			return Zone{}, err
		}
		if len(zones) > 0 {
			return zones[0], nil
		}
	}
	return Zone{}, fmt.Errorf("%s isn't on this Cloudflare account, or the token can't read it", domain)
}

// Records returns every record with this exact name, of any type.
func (c *Client) Records(ctx context.Context, zone, name string) ([]Record, error) {
	var out []Record
	err := c.call(ctx, http.MethodGet, "/zones/"+zone+"/dns_records?name.exact="+url.QueryEscape(name), nil, &out)
	return out, err
}

// Commented returns the zone's records with this exact comment, e.g. the
// ones dockarr created.
func (c *Client) Commented(ctx context.Context, zone, comment string) ([]Record, error) {
	var out []Record
	err := c.call(ctx, http.MethodGet, "/zones/"+zone+"/dns_records?per_page=1000&comment.exact="+url.QueryEscape(comment), nil, &out)
	return out, err
}

// CreateRecord adds a record.
func (c *Client) CreateRecord(ctx context.Context, zone string, r Record) error {
	return c.call(ctx, http.MethodPost, "/zones/"+zone+"/dns_records", r, nil)
}

// UpdateRecord changes a record.
func (c *Client) UpdateRecord(ctx context.Context, zone, id string, r Record) error {
	return c.call(ctx, http.MethodPatch, "/zones/"+zone+"/dns_records/"+id, r, nil)
}

// DeleteRecord removes a record.
func (c *Client) DeleteRecord(ctx context.Context, zone, id string) error {
	return c.call(ctx, http.MethodDelete, "/zones/"+zone+"/dns_records/"+id, nil, nil)
}

// FindTunnel returns the account's tunnel with this name, or nil.
func (c *Client) FindTunnel(ctx context.Context, account, name string) (*Tunnel, error) {
	var out []Tunnel
	if err := c.call(ctx, http.MethodGet, "/accounts/"+account+"/cfd_tunnel?is_deleted=false&name="+url.QueryEscape(name), nil, &out); err != nil {
		return nil, err
	}
	for _, t := range out {
		if t.Name == name {
			return &t, nil
		}
	}
	return nil, nil
}

// CreateTunnel creates a tunnel configured from Cloudflare (by SetIngress).
func (c *Client) CreateTunnel(ctx context.Context, account, name string) (Tunnel, error) {
	var t Tunnel
	err := c.call(ctx, http.MethodPost, "/accounts/"+account+"/cfd_tunnel", map[string]string{"name": name, "config_src": "cloudflare"}, &t)
	return t, err
}

// TunnelToken returns the token cloudflared runs the tunnel with.
func (c *Client) TunnelToken(ctx context.Context, account, id string) (string, error) {
	var tok string
	err := c.call(ctx, http.MethodGet, "/accounts/"+account+"/cfd_tunnel/"+id+"/token", nil, &tok)
	return tok, err
}

// Ingress returns the tunnel's rules.
func (c *Client) Ingress(ctx context.Context, account, id string) ([]Ingress, error) {
	var out struct {
		Config struct {
			Ingress []Ingress `json:"ingress"`
		} `json:"config"`
	}
	err := c.call(ctx, http.MethodGet, "/accounts/"+account+"/cfd_tunnel/"+id+"/configurations", nil, &out)
	return out.Config.Ingress, err
}

// SetIngress replaces the tunnel's rules. The last rule must be a catch-all
// (no hostname).
func (c *Client) SetIngress(ctx context.Context, account, id string, rules []Ingress) error {
	body := map[string]any{"config": map[string]any{"ingress": rules}}
	return c.call(ctx, http.MethodPut, "/accounts/"+account+"/cfd_tunnel/"+id+"/configurations", body, nil)
}
