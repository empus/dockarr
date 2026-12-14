package setup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/progress"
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
		if err := s.roomFor(ctx, w, s.updateNeed(ctx, list), fmt.Sprintf("Updating %d app%s", len(list), plural(len(list)))); err != nil {
			return fmt.Errorf("%w. Nothing was updated", err)
		}
		fmt.Fprintf(w, "› Downloading %d new version%s while the apps keep running\n", len(list), plural(len(list)))
		if err := s.pullAll(ctx, w, list); err != nil {
			return fmt.Errorf("%w. Nothing was updated", err)
		}
		for i, u := range list {
			name := s.AppName(u.App)
			fmt.Fprintf(w, "\n› [%d/%d] %s %s → %s\n", i+1, len(list), name, u.Current, u.Latest)
			start := time.Now()
			err := s.updateApp(ctx, w, u.App, u.Latest)
			if err == nil {
				err = s.waitUp(ctx, w, u.App)
			}
			if err != nil {
				return fmt.Errorf("%s: %w%s", name, err, s.notDone(list[i+1:]))
			}
			fmt.Fprintf(w, "  %s updated in %s\n", name, time.Since(start).Round(time.Second))
		}
		fmt.Fprintf(w, "\nAll %d updated.\n", len(list))
		s.pruneAfterUpdate(ctx, w)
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

// pullAll downloads every new image, three at a time, saying which start,
// which finish, and every few seconds which are still downloading.
func (s *Service) pullAll(ctx context.Context, w io.Writer, list []Update) error {
	var mu sync.Mutex
	var errs []error
	var active []string // names downloading now, in the order they started
	finished := 0
	var wg sync.WaitGroup
	sem := make(chan struct{}, 3)
	stop := progress.Still(w, func(d time.Duration) string {
		mu.Lock()
		defer mu.Unlock()
		if len(active) == 0 {
			return ""
		}
		return fmt.Sprintf("  … still downloading %s (%d of %d done, %s)", strings.Join(active, ", "), finished, len(list), d)
	})
	defer stop()
	for _, u := range list {
		mf, _ := s.stack.Catalog().Get(u.App)
		ref, name := mf.Image+":"+u.Latest, s.AppName(u.App)
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			mu.Lock()
			active = append(active, name)
			fmt.Fprintf(w, "  ↓ %s %s\n", name, u.Latest)
			mu.Unlock()
			start := time.Now()
			_, err := s.docker.Run(ctx, nil, "pull", ref)
			if err == nil {
				s.markReady(u.App, u.Latest)
			}
			mu.Lock()
			defer mu.Unlock()
			active = slices.DeleteFunc(active, func(a string) bool { return a == name })
			finished++
			if err != nil {
				fmt.Fprintf(w, "  ✗ %s: %v\n", ref, err)
				errs = append(errs, fmt.Errorf("download %s: %w", ref, err))
				return
			}
			fmt.Fprintf(w, "  ✓ %s %s (%d of %d, %s)\n", name, u.Latest, finished, len(list), time.Since(start).Round(time.Second))
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// waitUp waits for an updated app to run again, and to be healthy when it
// has a health check. One still starting when the time's up isn't a failure.
func (s *Service) waitUp(ctx context.Context, w io.Writer, id string) error {
	var mu sync.Mutex
	var st, health string
	fmt.Fprintf(w, "Waiting for %s to start\n", s.AppName(id))
	stop := progress.Still(w, func(d time.Duration) string {
		mu.Lock()
		defer mu.Unlock()
		state := strings.TrimSpace(st + " " + health)
		if state == "" {
			state = "not started yet"
		}
		return fmt.Sprintf("  … %s: %s (%s, up to %s)", s.AppName(id), state, d, upWithin)
	})
	s.waitFor(ctx, upWithin, func() bool {
		mu.Lock()
		defer mu.Unlock()
		st, health, _ = s.containerState(ctx, id)
		return st == "running" && (health == "" || health == "healthy") || health == "unhealthy" || st == "exited" || st == "dead"
	})
	stop()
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

// pruneAfterUpdate removes the image versions an update left behind: the
// one before the version an app can roll back to.
func (s *Service) pruneAfterUpdate(ctx context.Context, w io.Writer) {
	fmt.Fprintln(w, "\n› Removing old versions of the apps' images")
	freed, err := s.PruneImages(ctx, w)
	if err != nil {
		fmt.Fprintf(w, "  skipped: %v\n", err)
		return
	}
	fmt.Fprintf(w, "  %s freed\n", formatBytes(freed))
}

// prepullRoom is what the Docker disk keeps free after a download in the
// background; the download waits for Update all when there's less.
const prepullRoom = 5 << 30

// prepull downloads the new versions the last check found, one at a time,
// in the background, so Update all only backs up and restarts the apps. It
// skips one when the disk is short of room, and stops at the first failure:
// Update all downloads what's missing.
func (s *Service) prepull(ctx context.Context) {
	s.upd.mu.Lock()
	list := slices.Clone(s.upd.updates)
	s.upd.mu.Unlock()
	all, err := s.images(ctx)
	if err != nil || len(list) == 0 {
		return
	}
	for _, u := range list {
		mf, _ := s.stack.Catalog().Get(u.App)
		if _, ok := imageSize(all, mf.Image, u.Latest); ok {
			s.markReady(u.App, u.Latest)
			continue
		}
		size, _ := imageSize(all, mf.Image, u.Current)
		if !s.roomToPull(ctx, size) {
			slog.Info("update not downloaded in the background: too little space", "app", u.App)
			continue
		}
		pctx, cancel := context.WithTimeout(ctx, time.Hour)
		_, err := s.docker.Run(pctx, nil, "pull", mf.Image+":"+u.Latest)
		cancel()
		if err != nil {
			slog.Info("update not downloaded in the background", "app", u.App, "err", err)
			return
		}
		s.markReady(u.App, u.Latest)
	}
}

// roomToPull reports whether the Docker disk has room for an image of
// about size bytes and stays under the warning level afterwards.
func (s *Service) roomToPull(ctx context.Context, size int64) bool {
	disks, err := s.readSystem(ctx)
	if err != nil {
		return !s.mac() // Docker Desktop's disk isn't readable; Linux's should be
	}
	for _, d := range disks {
		if slices.Contains(d.Holds, holdDocker) || len(disks) == 1 {
			after := Space{Total: d.Total, Used: d.Used + size, Free: d.Free - size}
			if after.Free < prepullRoom || after.Pct() >= sysWarnPct {
				return false
			}
		}
	}
	return true
}

// markReady records that an update's new version is downloaded.
func (s *Service) markReady(app, tag string) {
	s.upd.mu.Lock()
	defer s.upd.mu.Unlock()
	for i, u := range s.upd.updates {
		if u.App == app && u.Latest == tag {
			s.upd.updates[i].Ready = true
		}
	}
}
