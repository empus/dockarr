package wiring

import (
	"context"
	"encoding/json"
	"html"
	"strings"
	"time"
)

// Prowlarr's messages when a site refuses an indexer, made readable.

// siteError keeps the site's own words from Prowlarr's message, e.g.
// "Unable to connect to indexer, check the log … Error: Invalid login!".
func siteError(msg string) string {
	if i := strings.LastIndex(msg, "Error:"); i >= 0 && strings.TrimSpace(msg[i+6:]) != "" {
		return strings.TrimSpace(msg[i+6:])
	}
	return msg
}

// siteAnswer returns what the site replied to a failed test, which Prowlarr
// logs but leaves out of its API error (e.g. only "Forbidden"), as
// ` The site said: "…"`, or "" if it didn't log one. Prowlarr writes its log
// just after it answers, so this waits up to 3 seconds for the entry.
func siteAnswer(ctx context.Context, a api, since time.Time) string {
	for range 10 {
		if said := loggedReply(ctx, a, since); said != "" {
			return ` The site said: "` + said + `"`
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(300 * time.Millisecond):
		}
	}
	return ""
}

// loggedReply is the body of the newest "HTTP Error" warning Prowlarr logged
// since a time, made readable.
func loggedReply(ctx context.Context, a api, since time.Time) string {
	var res struct {
		Records []struct {
			Time    time.Time `json:"time"`
			Message string    `json:"message"`
		} `json:"records"`
	}
	if a.get(ctx, "/log?page=1&pageSize=20&sortKey=time&sortDirection=descending&level=warn", &res) != nil {
		return ""
	}
	for _, rec := range res.Records {
		if rec.Time.Before(since.Add(-2 * time.Second)) {
			break
		}
		// "HTTP Error - Res: HTTP/2.0 [GET] <url>: 403.Forbidden (38 bytes)\n<body>"
		head, body, ok := strings.Cut(rec.Message, "\n")
		if ok && strings.HasPrefix(head, "HTTP Error - Res:") {
			return tidyBody(body)
		}
	}
	return ""
}

// tidyBody makes a response body readable: a JSON error's message, or the
// text of an HTML page, shortened.
func tidyBody(body string) string {
	var j map[string]any
	if json.Unmarshal([]byte(body), &j) == nil {
		for _, k := range []string{"error", "message", "msg"} {
			if s := str(j[k]); s != "" {
				return s
			}
		}
	}
	t := strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(body, " "))), " ")
	if len(t) > 200 {
		t = t[:200] + "…"
	}
	return t
}
