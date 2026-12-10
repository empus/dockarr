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
// restarting, and when they work again. A stopped app isn't reported: the
// stack restarts apps that crash, so one that stays stopped was stopped on
// purpose. It only reads; it doesn't restart anything.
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
