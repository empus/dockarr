// Package notify sends dockarr's alerts to a Discord webhook and to
// Pushover. Errors never include the webhook URL or the Pushover keys, since
// they're secrets.
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Default APIs; replaceable in tests.
const (
	DiscordAPI  = "https://discord.com/api/webhooks/"
	PushoverAPI = "https://api.pushover.net/1/"
)

// Kind is what a message is about.
type Kind int

const (
	Problem Kind = iota // something broke and dockarr couldn't fix it
	Fixed               // a problem dockarr told you about is over
	Repair              // dockarr fixed something by itself
	Test                // a test message from Settings
	Update              // a newer version of an app is out
)

// Message is one alert.
type Message struct {
	Kind  Kind
	Title string
	Text  string
	// Topic says what area it's about, for routing it to IRC channels.
	// Empty means an app.
	Topic string
}

// Topics of messages that aren't about one app.
const (
	TopicVPN       = "vpn"
	TopicStorage   = "storage" // the share, scratch disk and NAS
	TopicBackups   = "backups"
	TopicDownloads = "downloads" // downloads waiting for a manual import
)

// Targets are where messages go; empty fields are off.
type Targets struct {
	Discord       string // webhook URL
	PushoverUser  string // user or group key
	PushoverToken string // application token
}

// HasDiscord reports whether a Discord webhook is set.
func (t Targets) HasDiscord() bool { return t.Discord != "" }

// HasPushover reports whether both of Pushover's keys are set.
func (t Targets) HasPushover() bool { return t.PushoverUser != "" && t.PushoverToken != "" }

// Client sends messages.
type Client struct {
	HTTP        *http.Client
	DiscordAPI  string
	PushoverAPI string
}

// webhookPath is the ID and token at the end of a Discord webhook URL.
var webhookPath = regexp.MustCompile(`^https://(?:(?:ptb|canary)\.)?discord(?:app)?\.com/api(?:/v\d+)?/webhooks/(\d+/[\w-]+)/?$`)

// webhook returns where to send to for a Discord webhook URL. Only Discord's
// own webhook URLs are accepted, so a setting can't point dockarr anywhere
// else.
func (c *Client) webhook(u string) (string, error) {
	m := webhookPath.FindStringSubmatch(strings.TrimSpace(u))
	if m == nil {
		return "", errors.New("that isn't a Discord webhook URL (https://discord.com/api/webhooks/…)")
	}
	return c.DiscordAPI + m[1], nil
}

// Send sends m to every target that's set.
func (c *Client) Send(ctx context.Context, t Targets, m Message) error {
	var errs []error
	if t.HasDiscord() {
		if err := c.discord(ctx, t.Discord, m); err != nil {
			errs = append(errs, fmt.Errorf("Discord: %w", err))
		}
	}
	if t.HasPushover() {
		if err := c.pushover(ctx, t, m); err != nil {
			errs = append(errs, fmt.Errorf("Pushover: %w", err))
		}
	}
	return errors.Join(errs...)
}

// Discord's embed colours by kind: red, green, blue, grey and purple.
var colours = map[Kind]int{Problem: 0xd9534f, Fixed: 0x3fb950, Repair: 0x58a6ff, Test: 0x8b949e, Update: 0xa371f7}

func (c *Client) discord(ctx context.Context, hook string, m Message) error {
	u, err := c.webhook(hook)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{
		"username": "dockarr",
		"embeds":   []map[string]any{{"title": cut(m.Title, 250), "description": cut(m.Text, 4000), "color": colours[m.Kind]}},
	})
	_, err = c.do(ctx, http.MethodPost, u, "application/json", string(body))
	return err
}

// WebhookName checks a Discord webhook without posting to it, and returns
// its name.
func (c *Client) WebhookName(ctx context.Context, hook string) (string, error) {
	u, err := c.webhook(hook)
	if err != nil {
		return "", err
	}
	raw, err := c.do(ctx, http.MethodGet, u, "", "")
	var w struct{ Name string }
	if err == nil {
		err = json.Unmarshal(raw, &w)
	}
	return w.Name, err
}

func (c *Client) pushover(ctx context.Context, t Targets, m Message) error {
	priority := "-1" // quiet: no sound or vibration
	if m.Kind == Problem || m.Kind == Test {
		priority = "0"
	}
	form := url.Values{"token": {t.PushoverToken}, "user": {t.PushoverUser}, "title": {cut(m.Title, 250)}, "message": {cut(m.Text, 1000)}, "priority": {priority}}
	_, err := c.do(ctx, http.MethodPost, c.PushoverAPI+"messages.json", "application/x-www-form-urlencoded", form.Encode())
	return err
}

// PushoverDevices checks Pushover's keys without sending anything, and
// returns the user's devices.
func (c *Client) PushoverDevices(ctx context.Context, t Targets) ([]string, error) {
	form := url.Values{"token": {t.PushoverToken}, "user": {t.PushoverUser}}
	raw, err := c.do(ctx, http.MethodPost, c.PushoverAPI+"users/validate.json", "application/x-www-form-urlencoded", form.Encode())
	var r struct{ Devices []string }
	if err == nil {
		err = json.Unmarshal(raw, &r)
	}
	return r.Devices, err
}

// do makes a request and returns the body of a 2xx answer. Errors leave out
// the URL, which holds Discord's webhook token.
func (c *Client) do(ctx context.Context, method, u, ctype, body string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, strings.NewReader(body))
	if err != nil {
		return nil, errors.New("bad request")
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, err
	}
	defer resp.Body.Close()
	var raw json.RawMessage
	_ = json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&raw)
	if resp.StatusCode/100 != 2 {
		var e struct {
			Message string   // Discord
			Errors  []string // Pushover
		}
		_ = json.Unmarshal(raw, &e)
		why := strings.Join(append(e.Errors, e.Message), " ")
		if why = strings.TrimSpace(why); why == "" {
			why = resp.Status
		}
		return nil, fmt.Errorf("%s (HTTP %d)", why, resp.StatusCode)
	}
	return raw, nil
}

// cut shortens s to at most n characters.
func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
