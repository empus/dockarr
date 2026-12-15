package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// LogLine is one log entry sent over the logs stream.
type LogLine struct {
	Time string `json:"t"`
	Line string `json:"l"`
}

// sse prepares w for Server-Sent Events and returns a send function.
func sse(w http.ResponseWriter) func(event string, v any) error {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(w)
	return func(event string, v any) error {
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
			return err
		}
		return rc.Flush()
	}
}

// streamStats pushes a "stats" event with every collector sample.
func (s *Server) streamStats(w http.ResponseWriter, r *http.Request) {
	ch, cancel := s.Stats.Subscribe()
	defer cancel()
	send := sse(w)
	if err := send("stats", s.Stats.Snapshot()); err != nil {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case snap := <-ch:
			if err := send("stats", snap); err != nil {
				return
			}
		}
	}
}

// streamLogs sends the last ?tail=N lines (default 500, max 5000) then
// follows new output as "log" events. Docker prefixes each line with an
// RFC 3339 timestamp, which is split out into LogLine.Time.
func (s *Server) streamLogs(w http.ResponseWriter, r *http.Request) {
	tail, err := strconv.Atoi(r.URL.Query().Get("tail"))
	if err != nil || tail <= 0 {
		tail = 500
	}
	tail = min(tail, 5000)

	c, err := s.inspect(r.Context(), r.PathValue("id"))
	if err != nil {
		http.Error(w, "container not found", http.StatusNotFound)
		return
	}
	rc, err := s.Docker.Logs(r.Context(), c.ID, tail, true)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	defer rc.Close()

	send := sse(w)
	lines := make(chan LogLine)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(rc)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			ts, line, _ := strings.Cut(sc.Text(), " ")
			select {
			case lines <- LogLine{Time: ts, Line: line}:
			case <-r.Context().Done():
				return
			}
		}
	}()

	ping := time.NewTicker(25 * time.Second) // keep proxies from timing out idle streams
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			http.NewResponseController(w).Flush()
		case l, ok := <-lines:
			if !ok {
				send("end", nil)
				return
			}
			if err := send("log", l); err != nil {
				return
			}
		}
	}
}
