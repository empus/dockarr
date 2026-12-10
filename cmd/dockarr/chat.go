package main

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/chat"
	"github.com/empus/dockarr/internal/docker"
	"github.com/empus/dockarr/internal/heal"
	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/tautulli"
	"github.com/empus/dockarr/internal/wiring"
)

// chatSystem is what the IRC bots read and do in the rest of dockarr.
type chatSystem struct {
	docker   *docker.Client
	setup    *setup.Service
	wirer    *wiring.Wirer
	healer   *heal.Job
	tautulli *tautulli.Client
	restart  func(ctx context.Context, service string) error // set once the API exists
}

func (s *chatSystem) Health(ctx context.Context) ([]chat.AppHealth, error) {
	list, err := s.docker.List(ctx)
	if err != nil {
		return nil, err
	}
	events, _ := s.healer.Events()
	problem := map[string]string{} // app name → its latest unresolved problem
	seen := map[string]bool{}
	for _, e := range events { // newest first
		if !seen[e.App] {
			seen[e.App] = true
			if !e.OK {
				problem[e.App] = e.Message
			}
		}
	}
	var out []chat.AppHealth
	for _, c := range list {
		if c.Project != stack.Project || c.Service == "" {
			continue
		}
		name := s.setup.AppName(c.Service)
		tag := ""
		if i := strings.LastIndex(c.Image, ":"); i > 0 && !strings.Contains(c.Image[i:], "/") {
			tag = c.Image[i+1:]
		}
		out = append(out, chat.AppHealth{ID: c.Service, Name: name, State: c.State, Health: c.Health, Version: tag,
			Problem: problem[name], Since: time.Unix(c.Created, 0)})
	}
	return out, nil
}

func (s *chatSystem) Storage(ctx context.Context) (setup.Storage, error) { return s.setup.Storage(ctx) }
func (s *chatSystem) VPN(ctx context.Context) setup.VPNStatus            { return s.setup.VPN(ctx) }
func (s *chatSystem) Recheck(ctx context.Context) bool                   { return s.healer.Once(ctx) }
func (s *chatSystem) Location(ctx context.Context) *time.Location        { return s.setup.Location(ctx) }

func (s *chatSystem) GluetunProxy(ctx context.Context) (func(context.Context) (net.Conn, error), string, string, error) {
	return s.wirer.GluetunProxy(ctx)
}

func (s *chatSystem) Restart(ctx context.Context, app string) error {
	if s.restart == nil {
		return fmt.Errorf("dockarr is still starting")
	}
	return s.restart(ctx, app)
}

func (s *chatSystem) Streams(ctx context.Context) ([]chat.Stream, error) {
	a, err := s.tautulli.Activity(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]chat.Stream, 0, len(a.Sessions))
	for _, x := range a.Sessions {
		title := string(x.FullTitle)
		if title == "" {
			title = string(x.Title)
		}
		out = append(out, chat.Stream{User: string(x.User), Title: title, State: string(x.State),
			Quality: string(x.Quality), Progress: float64(x.Progress) / 100, Transcode: x.Decision == "transcode"})
	}
	return out, nil
}

func (s *chatSystem) RecentlyAdded(ctx context.Context, n int) ([]chat.Added, error) {
	var raw struct {
		Items []struct {
			MediaType        tautulli.Text `json:"media_type"`
			Title            tautulli.Text `json:"title"`
			ParentTitle      tautulli.Text `json:"parent_title"`
			GrandparentTitle tautulli.Text `json:"grandparent_title"`
			Year             tautulli.Num  `json:"year"`
			AddedAt          tautulli.Text `json:"added_at"`
		} `json:"recently_added"`
	}
	if err := s.tautulli.Call(ctx, "get_recently_added", url.Values{"count": {strconv.Itoa(n)}}, time.Minute, &raw); err != nil {
		return nil, err
	}
	out := make([]chat.Added, 0, len(raw.Items))
	for _, it := range raw.Items {
		title := string(it.Title)
		switch it.MediaType {
		case "episode":
			title = string(it.GrandparentTitle) + " · " + title
		case "season":
			title = string(it.ParentTitle) + " · " + title
		case "movie":
			if it.Year > 0 {
				title += fmt.Sprintf(" (%d)", int(it.Year))
			}
		}
		at, _ := strconv.ParseInt(string(it.AddedAt), 10, 64)
		out = append(out, chat.Added{Title: title, Type: string(it.MediaType), At: time.Unix(at, 0)})
	}
	return out, nil
}
