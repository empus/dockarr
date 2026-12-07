package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSend(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+string(body))
		switch r.URL.Path {
		case "/hooks/123/tok-EN":
			if r.Method == http.MethodGet {
				w.Write([]byte(`{"name":"alerts"}`))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/po/messages.json":
			w.Write([]byte(`{"status":1}`))
		case "/po/users/validate.json":
			w.Write([]byte(`{"status":1,"devices":["phone"]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"message":"Unknown Webhook"}`))
		}
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), DiscordAPI: srv.URL + "/hooks/", PushoverAPI: srv.URL + "/po/"}
	tg := Targets{Discord: "https://discord.com/api/webhooks/123/tok-EN", PushoverUser: "u1", PushoverToken: "a1"}
	ctx := context.Background()

	if err := c.Send(ctx, tg, Message{Kind: Problem, Title: "Sonarr", Text: "Unhealthy."}); err != nil {
		t.Fatal(err)
	}
	var embed struct {
		Embeds []struct {
			Title, Description string
			Color              int
		}
	}
	if len(got) != 2 || json.Unmarshal([]byte(strings.SplitN(got[0], " ", 3)[2]), &embed) != nil ||
		embed.Embeds[0].Title != "Sonarr" || embed.Embeds[0].Color != colours[Problem] {
		t.Fatalf("calls = %q", got)
	}
	form, _ := url.ParseQuery(strings.SplitN(got[1], " ", 3)[2])
	if form.Get("user") != "u1" || form.Get("token") != "a1" || form.Get("priority") != "0" || form.Get("message") != "Unhealthy." {
		t.Fatalf("pushover form = %v", form)
	}
	got = nil
	c.Send(ctx, tg, Message{Kind: Repair, Title: "qBittorrent", Text: "Fixed."})
	if form, _ := url.ParseQuery(strings.SplitN(got[1], " ", 3)[2]); form.Get("priority") != "-1" {
		t.Errorf("a repair should be quiet: %v", form)
	}

	if name, err := c.WebhookName(ctx, tg.Discord); err != nil || name != "alerts" {
		t.Errorf("WebhookName = %q, %v", name, err)
	}
	if d, err := c.PushoverDevices(ctx, tg); err != nil || len(d) != 1 {
		t.Errorf("PushoverDevices = %v, %v", d, err)
	}

	// A bad webhook's error says why, without its token.
	_, err := c.WebhookName(ctx, "https://discordapp.com/api/webhooks/999/secret-tok")
	if err == nil || !strings.Contains(err.Error(), "Unknown Webhook") || strings.Contains(err.Error(), "secret-tok") {
		t.Errorf("err = %v", err)
	}
}

// Only Discord's webhook URLs are accepted, so the setting can't send
// requests anywhere else.
func TestWebhookOnlyDiscord(t *testing.T) {
	c := &Client{DiscordAPI: DiscordAPI}
	for _, u := range []string{
		"https://discord.com/api/webhooks/1/a",
		"https://canary.discord.com/api/webhooks/1/a_b-C",
		"https://discordapp.com/api/v10/webhooks/1/a",
	} {
		if got, err := c.webhook(u); err != nil || got != DiscordAPI+strings.SplitN(u, "/webhooks/", 2)[1] {
			t.Errorf("%s: %q, %v", u, got, err)
		}
	}
	for _, u := range []string{
		"http://discord.com/api/webhooks/1/a",
		"https://evil.example/api/webhooks/1/a",
		"https://discord.com.evil.example/api/webhooks/1/a",
		"https://discord.com/api/webhooks/1/a/../../x",
		"https://discord.com/api/webhooks/1/a?x=1",
	} {
		if _, err := c.webhook(u); err == nil {
			t.Errorf("%s accepted", u)
		}
	}
}
