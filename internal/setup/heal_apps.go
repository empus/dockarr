package setup

import (
	"context"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/stack"
)

// downAfter is how many heal rounds in a row (a minute apart) an app must
// be unhealthy or restarting before it's reported, so a slow start or a
// quick restart isn't.
const downAfter = 2

// WatchApps reports the stack's apps that stay unhealthy or keep
// restarting, and when they work again. It also finds apps Docker couldn't
// start (a port taken, a folder it couldn't mount: Docker says why), and
// starts them again, at most hourly. An app stopped without an error isn't
// reported: the stack restarts apps that crash, so it was stopped on
// purpose. Nor is one a backup stopped.
func (s *Service) WatchApps(ctx context.Context, note Note) {
	e, err := s.env(ctx)
	if err != nil {
		return
	}
	out, err := s.docker.Run(ctx, nil, "ps", "--all", "--filter", "label=com.docker.compose.project="+stack.Project,
		"--format", `{{.Label "com.docker.compose.service"}}`+"\t{{.State}}\t{{.Status}}")
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.appsDown == nil {
		s.appsDown = map[string]int{}
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) < 3 || !e.on(f[0]) {
			continue
		}
		id, state, status := f[0], f[1], f[2]
		var why string
		switch {
		case (state == "exited" || state == "created") && !s.held[id]:
			why = s.startFailed(ctx, id)
		case state == "restarting":
			why = "Keeps restarting: it stops soon after it starts. Its logs on the Apps page say why."
		case state == "running" && strings.Contains(status, "(unhealthy)"):
			why = "Unhealthy: its health check keeps failing. Its logs on the Apps page say why."
			if id == gluetun {
				why = "Down: Gluetun's health check keeps failing, so the apps that use the VPN can't connect."
			}
		}
		was := s.appsDown[id]
		switch {
		case why != "":
			s.appsDown[id]++
			if s.appsDown[id] == downAfter {
				note(s.AppName(id), why, false)
			}
			if state != "running" && state != "restarting" && s.appsDown[id] >= downAfter {
				s.mu.Unlock()
				s.startAgain(ctx, id, note)
				s.mu.Lock()
			}
		case strings.Contains(status, "(health: starting)"):
			// not known yet
		case state == "running" && was >= downAfter:
			note(s.AppName(id), "Working again.", true)
			delete(s.appsDown, id)
		default:
			delete(s.appsDown, id)
		}
	}
}

// startFailed says why Docker couldn't start an app, or "" when it was
// stopped without an error. Call with mu held.
func (s *Service) startFailed(ctx context.Context, id string) string {
	out, err := s.docker.Run(ctx, nil, "inspect", "-f", "{{.State.Error}}", s.stack.Container(id))
	if msg := strings.TrimSpace(out); err == nil && msg != "" {
		return "Didn't start: " + msg + ". dockarr tries to start it again every hour; Start on its app page tries now."
	}
	return ""
}

// startAgain starts an app Docker couldn't start, at most hourly, and says
// when that worked.
func (s *Service) startAgain(ctx context.Context, id string, note Note) {
	s.mu.Lock()
	if s.appsStarted == nil {
		s.appsStarted = map[string]time.Time{}
	}
	due := time.Since(s.appsStarted[id]) >= time.Hour
	if due {
		s.appsStarted[id] = time.Now()
	}
	s.mu.Unlock()
	if !due {
		return
	}
	if _, err := s.docker.Run(ctx, nil, "start", s.stack.Container(id)); err == nil {
		s.mu.Lock()
		delete(s.appsDown, id)
		s.mu.Unlock()
		note(s.AppName(id), "Started again: it hadn't started before.", true)
	}
}

// AppName is a service's name for people, e.g. "qBittorrent".
func (s *Service) AppName(id string) string {
	if id == gluetun {
		return "The VPN"
	}
	if m, ok := s.stack.Catalog().Get(id); ok {
		return m.Name
	}
	return id
}

// Location is the stack's time zone setting, or UTC.
func (s *Service) Location(ctx context.Context) *time.Location {
	e, err := s.env(ctx)
	if err != nil {
		return time.UTC
	}
	loc, err := time.LoadLocation(e.global("tz"))
	if err != nil {
		return time.UTC
	}
	return loc
}
