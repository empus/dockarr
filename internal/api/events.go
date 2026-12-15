package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/store"
)

// eventView is an event as the Events page shows it.
type eventView struct {
	ID      int64     `json:"id"`
	Time    time.Time `json:"time" doc:"When it last happened"`
	App     string    `json:"app" doc:"The app's name, or empty for dockarr itself"`
	Kind    string    `json:"kind" enum:"problem,warning,fixed,repair,action,update"`
	Message string    `json:"message"`
	Actor   string    `json:"actor,omitempty" doc:"Who did it, for actions"`
	Count   int       `json:"count" doc:"How many times it happened (repeats within 6 hours are merged)"`
	Open    bool      `json:"open" doc:"A problem or warning that isn't over yet"`
	Fix     *eventFix `json:"fix,omitempty" doc:"Where to look at it or fix it, when dockarr knows"`
}

// eventFix is the page an event's fix is on.
type eventFix struct {
	Page string `json:"page" enum:"settings,app,storage,backups,downloads,apps"`
	Step string `json:"step,omitempty" doc:"The Settings step, for page settings"`
	App  string `json:"app,omitempty" doc:"The service ID: for page app, or the app the repairs are for"`
	// Repairs and Changes: what Fix may put right in that one app, alone,
	// with run-setup-action apps/repair, and what each would change.
	Repairs []string `json:"repairs,omitempty" doc:"Repairs for run-setup-action apps/repair, input {app, repairs}"`
	Changes []string `json:"changes,omitempty" doc:"What those repairs change, e.g. \"qBittorrent category tv-sonarr → tv\""`
}

// storagePages are the self-heal notes about disks, fixed on the Storage page.
var storagePages = map[string]bool{"Media share": true, "System disk": true, "Scratch disk": true, "NAS": true}

// fixFor says where an event's fix is: the step whose check failed, the app
// it's about, the disks, backups or downloads. ids maps apps' names to IDs.
func fixFor(e store.Event, ids map[string]string) *eventFix {
	switch {
	case e.Kind == store.EventAction:
		return nil
	case strings.HasPrefix(e.Source, "checks/"):
		return &eventFix{Page: "settings", Step: strings.TrimPrefix(e.Source, "checks/")}
	case e.Source == "notify":
		return &eventFix{Page: "settings", Step: "notify"}
	case e.Source == "backups":
		return &eventFix{Page: "backups"}
	case e.Source == "updates/check" || e.Kind == store.EventUpdate:
		return &eventFix{Page: "apps"}
	case storagePages[e.App]:
		return &eventFix{Page: "storage"}
	case e.App == "VPN" || e.App == "The VPN":
		return &eventFix{Page: "settings", Step: "vpn"}
	case e.App == "Downloads" || e.App == "Imports":
		return &eventFix{Page: "downloads"}
	case ids[e.App] != "":
		return &eventFix{Page: "app", App: ids[e.App]}
	}
	return nil
}

type appProblems struct {
	App      string `json:"app"`
	ID       string `json:"id,omitempty" doc:"The app's service ID, when it's one of the stack's"`
	Problems int    `json:"problems"`
	Warnings int    `json:"warnings"`
}

type eventStatus struct {
	Unread int           `json:"unread" doc:"Problems since you last looked at the Events page"`
	LastID int64         `json:"lastId" doc:"The newest event's ID, to mark as seen"`
	Open   []appProblems `json:"open" doc:"Each app with open problems or warnings, by name"`
}

// eventViews are the Events page's lists: each one's kinds.
var eventViews = map[string][]string{
	"open":    {store.EventProblem, store.EventWarning},
	"all":     {store.EventProblem, store.EventWarning, store.EventFixed, store.EventRepair, store.EventUpdate},
	"actions": {store.EventAction},
}

func (s *Server) registerEvents() {
	tags := []string{"events"}

	register(s, viewer, huma.Operation{
		OperationID: "list-events", Method: http.MethodGet, Path: "/api/events", Tags: tags,
		Summary:     "The event log, newest first",
		Description: "open: problems and warnings not over yet; all: everything the apps and dockarr reported, and new versions; actions: what people changed (admins only). Events are kept 90 days.",
	}, func(ctx context.Context, in *struct {
		View   string `query:"view" enum:"open,all,actions" default:"open"`
		App    string `query:"app" maxLength:"64"`
		Before int64  `query:"before" minimum:"0" doc:"Only events older than this (Unix milliseconds), to page back"`
		Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
	}) (*struct{ Body []eventView }, error) {
		if u, _ := userFrom(ctx); in.View == "actions" && levelOf(u) < admin {
			return nil, huma.Error403Forbidden("only admins can see what people changed")
		}
		q := store.EventQuery{Kinds: eventViews[in.View], App: in.App, Open: in.View == "open", Limit: in.Limit}
		if in.Before > 0 {
			q.Before = time.UnixMilli(in.Before)
		}
		list, err := s.Store.Events(ctx, q)
		if err != nil {
			return nil, fmt.Errorf("read events: %w", err)
		}
		out := make([]eventView, len(list))
		ids := s.appIDs(ctx)
		for i, e := range list {
			f := fixFor(e, ids)
			if f != nil && e.Open && strings.HasPrefix(e.Source, "checks/") && s.Setup != nil {
				app, problems := s.Setup.CheckFix(f.Step, e.Message)
				for _, p := range problems {
					f.App, f.Repairs, f.Changes = app, append(f.Repairs, p.Repair), append(f.Changes, p.Text)
				}
			}
			out[i] = eventView{ID: e.ID, Time: e.Time, App: e.App, Kind: e.Kind, Message: e.Message, Actor: e.Actor, Count: e.Count, Open: e.Open, Fix: f}
		}
		return &struct{ Body []eventView }{out}, nil
	})

	register(s, viewer, huma.Operation{
		OperationID: "event-status", Method: http.MethodGet, Path: "/api/events/status", Tags: tags,
		Summary: "How many problems you haven't seen, and which apps have open ones",
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body eventStatus }, error) {
		u, _ := userFrom(ctx)
		seen, err := s.Store.EventsSeen(ctx, u.ID)
		if err != nil {
			return nil, fmt.Errorf("read events: %w", err)
		}
		var out eventStatus
		if out.Unread, err = s.Store.CountEventsAfter(ctx, seen, store.EventProblem); err != nil {
			return nil, fmt.Errorf("read events: %w", err)
		}
		if out.LastID, err = s.Store.LastEventID(ctx); err != nil {
			return nil, fmt.Errorf("read events: %w", err)
		}
		open, err := s.Store.Events(ctx, store.EventQuery{Kinds: eventViews["open"], Open: true, Limit: 1000})
		if err != nil {
			return nil, fmt.Errorf("read events: %w", err)
		}
		out.Open = []appProblems{}
		ids := s.appIDs(ctx)
		at := map[string]int{}
		for _, e := range open {
			i, ok := at[e.App]
			if !ok {
				i = len(out.Open)
				at[e.App] = i
				out.Open = append(out.Open, appProblems{App: e.App, ID: ids[e.App]})
			}
			if e.Kind == store.EventProblem {
				out.Open[i].Problems++
			} else {
				out.Open[i].Warnings++
			}
		}
		return &struct{ Body eventStatus }{out}, nil
	})

	register(s, viewer, huma.Operation{
		OperationID: "see-events", Method: http.MethodPost, Path: "/api/events/seen", Tags: tags,
		Summary: "Mark the events up to an ID as seen, for the unread count",
	}, func(ctx context.Context, in *struct {
		Body struct {
			ID int64 `json:"id" minimum:"0"`
		}
	}) (*struct{}, error) {
		u, _ := userFrom(ctx)
		if err := s.Store.SetEventsSeen(ctx, u.ID, in.Body.ID); err != nil {
			return nil, fmt.Errorf("mark events seen: %w", err)
		}
		return &struct{}{}, nil
	})

	register(s, operator, huma.Operation{
		OperationID: "dismiss-event", Method: http.MethodPost, Path: "/api/events/{id}/dismiss", Tags: tags,
		Summary:     "Dismiss an open problem or warning",
		Description: "It opens again if it's reported again.", Errors: []int{404},
	}, func(ctx context.Context, in *struct {
		ID int64 `path:"id" minimum:"1"`
	}) (*struct{}, error) {
		err := s.Store.CloseEvent(ctx, in.ID)
		if errors.Is(err, store.ErrNotFound) {
			return nil, huma.Error404NotFound("no such event")
		}
		return &struct{}{}, err
	})
}

// appIDs maps the stack's apps' names for people to their service IDs.
func (s *Server) appIDs(ctx context.Context) map[string]string {
	out := map[string]string{}
	if s.Stack == nil || s.Setup == nil {
		return out
	}
	cfg, err := s.Stack.Config(ctx)
	if err != nil {
		return out
	}
	for id := range cfg.Services {
		out[s.Setup.AppName(id)] = id
	}
	return out
}

// unaudited are changes not worth an audit record: signing in and out,
// the start of a passkey ceremony, tests, and marking events seen.
var unaudited = []string{"/api/auth/login", "/api/auth/logout", "/api/auth/passkey/", "/api/auth/setup",
	"/api/passkeys/begin", "/api/chat/check", "/api/setup/plex/pin", "/api/events/seen"}

// auditMiddleware records, after it ran, each change a signed-in user
// makes: who, what (the operation and its path) and whether it worked.
// Never the request body, which can hold passwords and keys.
func (s *Server) auditMiddleware(ctx huma.Context, next func(huma.Context)) {
	next(ctx)
	op := ctx.Operation()
	u, ok := userFrom(ctx.Context())
	if !ok || op.Method == http.MethodGet || s.Store == nil {
		return
	}
	path := ctx.URL().Path
	for _, p := range unaudited {
		if strings.HasPrefix(path, p) {
			return
		}
	}
	e := store.Event{Kind: store.EventAction, Source: "audit", Actor: u.Username,
		Message: fmt.Sprintf("%s (%s %s)", op.Summary, op.Method, path)}
	if id := ctx.Param("id"); id != "" && s.Stack != nil && s.Setup != nil {
		if _, ok := s.Stack.Catalog().Get(id); ok {
			e.App = s.Setup.AppName(id)
		}
	}
	if st := ctx.Status(); st >= 400 {
		e.Message += fmt.Sprintf(": failed (%d)", st)
	}
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx.Context()), 10*time.Second)
	defer cancel()
	if _, _, err := s.Store.AddEvent(bg, e, 0); err != nil {
		slog.Warn("audit record not stored", "err", err)
	}
}
