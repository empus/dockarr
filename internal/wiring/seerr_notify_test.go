package wiring

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Seerr's Discord agent is pointed at dockarr's webhook, keeping the kinds
// you chose in Seerr apart from "available", which follows notify_available
// (on by default); Pushover, which isn't set up, is left alone; and it's
// changed only when it differs.
func TestSeerrNotify(t *testing.T) {
	agents := map[string]map[string]any{
		"discord": {"enabled": true, "types": 6, "options": map[string]any{"webhookUrl": "https://discord.com/api/webhooks/9/old"}},
	}
	var posts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/api/v1/settings/notifications/")
		if r.Method == http.MethodPost {
			posts = append(posts, name)
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			agents[name] = body
			return
		}
		json.NewEncoder(w).Encode(agents[name])
	}))
	defer srv.Close()
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	stk.UpdateService(ctx, "seerr", nil, map[string]string{"port_5055": port(srv)})
	hook := "https://discord.com/api/webhooks/1/tok"
	stk.UpdateGlobal(ctx, map[string]string{"discord_webhook": hook})

	if f, ok := w.CheckSeerrNotify(ctx); !ok || f.Status != Warn || f.Fix != "seerr" {
		t.Fatalf("before: %+v %v", f, ok)
	}
	var out bytes.Buffer
	if err := w.SeerrNotify(ctx, &out); err != nil {
		t.Fatal(err)
	}
	d := agents["discord"]
	if d["enabled"] != true || d["types"] != 14.0 || d["options"].(map[string]any)["webhookUrl"] != hook || strings.Join(posts, ",") != "discord" {
		t.Fatalf("discord = %v, posts %v", d, posts)
	}
	if err := w.SeerrNotify(ctx, &out); err != nil || len(posts) != 1 {
		t.Errorf("changed it again: %v %v", err, posts)
	}
	if f, ok := w.CheckSeerrNotify(ctx); !ok || f.Status != OK {
		t.Errorf("after: %+v %v", f, ok)
	}

	stk.UpdateGlobal(ctx, map[string]string{"notify_available": "false"})
	if f, _ := w.CheckSeerrNotify(ctx); f.Status != Warn || f.Fix != "seerr" {
		t.Errorf("setting turned off: %+v", f)
	}
	if err := w.SeerrNotify(ctx, &out); err != nil || agents["discord"]["types"] != 6.0 || len(posts) != 2 {
		t.Errorf("turned off: %v, discord = %v, posts %v", err, agents["discord"], posts)
	}
}
