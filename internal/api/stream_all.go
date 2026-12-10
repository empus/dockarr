package api

import (
	"bufio"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/stack"
)

// AppLogLine is one log entry of the combined logs stream.
type AppLogLine struct {
	App  string `json:"a"`
	Time string `json:"t"`
	Line string `json:"l"`
}

var appList = regexp.MustCompile(`^[a-z0-9_-]+(,[a-z0-9_-]+)*$`)

// streamAllLogs sends the last ?tail=N lines (default 200, max 1000) of
// each of the stack's containers and dockarr's own, or just those ?apps=
// names, then follows them all. Lines go out as "logs" events, in batches
// at most five times a second; they arrive in no particular order across
// apps, so the page sorts them by time.
func (s *Server) streamAllLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tail, err := strconv.Atoi(q.Get("tail"))
	if err != nil || tail <= 0 {
		tail = 200
	}
	tail = min(tail, 1000)
	var only []string
	if a := q.Get("apps"); a != "" {
		if !appList.MatchString(a) {
			http.Error(w, "apps: names separated by commas", http.StatusUnprocessableEntity)
			return
		}
		only = strings.Split(a, ",")
	}
	list, err := s.Docker.List(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	ctx := r.Context()
	lines := make(chan AppLogLine, 256)
	var wg sync.WaitGroup
	for _, c := range list {
		ours := c.Project == stack.Project || c.Name == "dockarr"
		app := c.Name
		if c.Project == stack.Project && c.Service != "" {
			app = c.Service // its container may be renamed
		}
		if !ours || only != nil && !slices.Contains(only, app) {
			continue
		}
		rc, err := s.Docker.Logs(ctx, c.ID, tail, true)
		if err != nil {
			continue // removed since the list was read
		}
		wg.Go(func() {
			defer rc.Close()
			sc := bufio.NewScanner(rc)
			sc.Buffer(make([]byte, 64*1024), 1024*1024)
			for sc.Scan() {
				ts, line, _ := strings.Cut(sc.Text(), " ")
				select {
				case lines <- AppLogLine{App: app, Time: ts, Line: line}:
				case <-ctx.Done():
					return
				}
			}
		})
	}
	go func() {
		wg.Wait()
		close(lines)
	}()

	send := sse(w)
	if err := send("ready", nil); err != nil {
		return
	}
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	var batch []AppLogLine
	for {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			http.NewResponseController(w).Flush()
		case l, ok := <-lines:
			if !ok {
				if len(batch) > 0 {
					send("logs", batch)
				}
				send("end", nil)
				return
			}
			batch = append(batch, l)
		case <-tick.C:
			if len(batch) == 0 {
				continue
			}
			if err := send("logs", batch); err != nil {
				return
			}
			batch = nil
		}
	}
}
