package setup

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/wiring"
)

// appServices are deployed by the apps step: the wired apps and their
// helpers.
var appServices = append(slices.Clone(wiring.Apps), wiring.Helpers...)

// folders resolves configured folders on the share once per task.
func (s *Service) folders(e *env) wiring.Folders {
	var mu sync.Mutex
	seen := map[string]string{}
	return func(ctx context.Context, rel string) string {
		mu.Lock()
		defer mu.Unlock()
		if dir, ok := seen[rel]; ok {
			return dir
		}
		seen[rel] = s.shareDir(ctx, e, rel)
		return seen[rel]
	}
}

// Wire connects the apps to each other, e.g. after the stack is applied.
func (s *Service) Wire(ctx context.Context, w io.Writer) error {
	e, err := s.env(ctx)
	if err != nil {
		return err
	}
	return s.wire(ctx, w, e)
}

// repairApp puts just the named problems right in one app, as a failed
// check's Fix does; nothing else in it or in any other app changes.
func (s *Service) repairApp(ctx context.Context, w io.Writer, e *env, in Input) error {
	if in.App == "" || len(in.Repairs) == 0 {
		return &InputError{"name the app and what to repair"}
	}
	return s.wirer.Repair(ctx, w, s.folders(e), in.App, in.Repairs)
}

// deployApps deploys the enabled apps (applying any pending changes,
// starting any stopped), then connects them.
func (s *Service) deployApps(ctx context.Context, w io.Writer, e *env, _ Input) error {
	if e.global("app_password") == "" {
		return &InputError{"set the app login password first"}
	}
	if err := s.deploy(ctx, w, e, appServices...); err != nil {
		return err
	}
	return s.wire(ctx, w, e)
}

// deploy applies the pending changes of those of ids that are enabled, and
// starts any of them that are stopped.
func (s *Service) deploy(ctx context.Context, w io.Writer, e *env, ids ...string) error {
	plan, err := s.stack.Plan(ctx)
	if err != nil {
		return err
	}
	var apply, start []string
	for _, id := range ids {
		if sc := e.cfg.Services[id]; sc == nil || !sc.Enabled {
			continue
		}
		if slices.ContainsFunc(plan.Changes, func(c stack.Change) bool { return c.Service == id }) {
			apply = append(apply, id)
		} else if st, _, _ := s.containerState(ctx, id); st != "running" {
			start = append(start, id)
		}
	}
	if len(apply) > 0 {
		run, err := s.stack.PrepareApply(ctx, apply)
		if err != nil {
			return err
		}
		if err := run(ctx, w); err != nil {
			return err
		}
		s.syncNewNames(ctx, w, e, apply)
	}
	for _, id := range start {
		fmt.Fprintf(w, "Starting %s\n", id)
		if _, err := s.docker.Run(ctx, w, "start", s.stack.Container(id)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) syncIndexers(ctx context.Context, w io.Writer, _ *env, _ Input) error {
	fmt.Fprintln(w, "Asking Prowlarr to sync its indexers to Sonarr and Radarr")
	return s.wirer.SyncIndexers(ctx)
}

func (s *Service) checkIndexers(ctx context.Context, _ io.Writer, _ *env) []Check {
	var out []Check
	for _, f := range s.wirer.CheckIndexers(ctx) {
		c := Check{ID: f.ID, Label: f.Label, Status: f.Status, Detail: f.Detail}
		if c.Status == Warn && strings.HasPrefix(f.ID, "sync-") {
			c.Fix = "sync"
		}
		out = append(out, c)
	}
	return out
}

func (s *Service) checkApps(ctx context.Context, _ io.Writer, e *env) []Check {
	login := Check{ID: "login", Label: "App login", Status: OK, Detail: e.global("app_username") + ", for every app's web UI"}
	if e.global("app_password") == "" {
		login.Status, login.Detail = Fail, "set a password above"
	}
	out := []Check{login}
	for _, f := range s.wirer.Check(ctx, s.folders(e)) {
		c := Check{ID: f.ID, Label: f.Label, Status: f.Status, Detail: f.Detail, Fix: f.Fix, Problems: f.Problems}
		if c.Status == Fail && c.Fix == "" {
			c.Fix = "deploy"
		}
		out = append(out, c)
	}
	return out
}

// moveLibrary moves Sonarr's shows or Radarr's movies to the quality
// profile Recyclarr adds. Only on request: it changes what gets upgraded.
func (s *Service) moveLibrary(id string) action {
	return func(ctx context.Context, w io.Writer, _ *env, _ Input) error {
		return s.wirer.MoveLibrary(ctx, w, id)
	}
}
