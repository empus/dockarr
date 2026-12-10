package setup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/catalog"
)

// upWithin is how long an updated app has to be running again before the
// next one is updated.
var upWithin = 3 * time.Minute

// PrepareUpdateAll reserves updating every app the last check found newer.
// The new images are downloaded first, a few at a time, while the apps keep
// running. Then each app is backed up and moved to its new version, one at
// a time, the VPN first and the apps on its network next, and dockarr waits
// for each to run again before the next. It stops at the first app that
// fails, leaving the rest as they were.
func (s *Service) PrepareUpdateAll() (func(context.Context, io.Writer) error, error) {
	s.upd.mu.Lock()
	list := slices.Clone(s.upd.updates)
	s.upd.mu.Unlock()
	if len(list) == 0 {
		return nil, &InputError{"there are no updates to install; check for updates again"}
	}
	release, err := s.reserve("updates", "update-all")
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, w io.Writer) error {
		defer release()
		s.updateOrder(list)
		fmt.Fprintf(w, "› Downloading %d new version%s while the apps keep running\n", len(list), plural(len(list)))
		if err := s.pullAll(ctx, w, list); err != nil {
			return fmt.Errorf("%w. Nothing was updated", err)
		}
		for i, u := range list {
			name := s.AppName(u.App)
			fmt.Fprintf(w, "\n› [%d/%d] %s %s → %s\n", i+1, len(list), name, u.Current, u.Latest)
			err := s.updateApp(ctx, w, u.App, u.Latest)
			if err == nil {
				err = s.waitUp(ctx, w, u.App)
			}
			if err != nil {
				return fmt.Errorf("%s: %w%s", name, err, s.notDone(list[i+1:]))
			}
		}
		fmt.Fprintf(w, "\nAll %d updated.\n", len(list))
		return nil
	}, nil
}

// updateOrder puts the VPN first, then the apps that share its network, then
// the rest by name, so nothing is recreated twice or loses its network.
func (s *Service) updateOrder(list []Update) {
	cat := s.stack.Catalog()
	rank := func(id string) int {
		mf, _ := cat.Get(id)
		switch {
		case slices.ContainsFunc(cat.Services, func(o catalog.Manifest) bool { return o.Network == id || o.VPN == id }):
			return 0
		case mf.Network != "" || mf.VPN != "":
			return 1
		}
		return 2
	}
	slices.SortStableFunc(list, func(a, b Update) int {
		return cmp.Or(cmp.Compare(rank(a.App), rank(b.App)), strings.Compare(a.App, b.App))
	})
}

// pullAll downloads every new image, three at a time.
func (s *Service) pullAll(ctx context.Context, w io.Writer, list []Update) error {
	var mu sync.Mutex
	var errs []error
	var wg sync.WaitGroup
	sem := make(chan struct{}, 3)
	for _, u := range list {
		mf, _ := s.stack.Catalog().Get(u.App)
		ref := mf.Image + ":" + u.Latest
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			_, err := s.docker.Run(ctx, nil, "pull", ref)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				fmt.Fprintf(w, "  ✗ %s: %v\n", ref, err)
				errs = append(errs, fmt.Errorf("download %s: %w", ref, err))
				return
			}
			fmt.Fprintf(w, "  ✓ %s\n", ref)
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// waitUp waits for an updated app to run again, and to be healthy when it
// has a health check. One still starting when the time's up isn't a failure.
func (s *Service) waitUp(ctx context.Context, w io.Writer, id string) error {
	var st, health string
	s.waitFor(ctx, upWithin, func() bool {
		st, health, _ = s.containerState(ctx, id)
		return st == "running" && (health == "" || health == "healthy") || health == "unhealthy" || st == "exited" || st == "dead"
	})
	switch {
	case st == "running" && (health == "" || health == "healthy"):
		fmt.Fprintf(w, "  ✓ %s is running\n", s.AppName(id))
	case st == "running" && health == "starting":
		fmt.Fprintf(w, "  %s is running and still starting up; moving on\n", s.AppName(id))
	default:
		return fmt.Errorf("it isn't running after the update (%s); its log on its app page says why. Roll it back there if it doesn't recover",
			strings.TrimSpace(st+" "+health))
	}
	return nil
}

// notDone names the apps left as they were.
func (s *Service) notDone(left []Update) string {
	if len(left) == 0 {
		return ""
	}
	names := make([]string, len(left))
	for i, u := range left {
		names[i] = s.AppName(u.App)
	}
	return ". Not updated: " + strings.Join(names, ", ")
}
