package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/version"
)

// Updates: dockarr pins every app's image tag. An update moves one app to a
// newer tag of the same shape (version.Latest) after backing up its data;
// a rollback puts that backup back and returns to the tag it had.

// checkEvery is how often dockarr looks for newer versions.
const checkEvery = 12 * time.Hour

// Update is a newer version of an app that's on.
type Update struct {
	App     string `json:"app"`
	Current string `json:"current" doc:"The tag it runs"`
	Latest  string `json:"latest" doc:"The newest tag of the same kind"`
	Major   bool   `json:"major" doc:"The first number changes, which usually means bigger changes"`
	Ready   bool   `json:"ready" doc:"Its new version is already downloaded, so updating only backs up and restarts it"`
}

// Rollback is how to undo an app's last update.
type Rollback struct {
	App    string    `json:"app"`
	From   string    `json:"from" doc:"The tag it was updated from"`
	To     string    `json:"to" doc:"The tag it was updated to"`
	Backup string    `json:"backup,omitempty" doc:"Its data from just before the update; empty for an app without data"`
	Prev   string    `json:"-"` // the tag setting before, empty for the catalog's
	At     time.Time `json:"at"`
}

// Updates is what's known about newer versions.
type Updates struct {
	Updates   []Update   `json:"updates"`
	Rollbacks []Rollback `json:"rollbacks"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"`
	Errors    []string   `json:"errors" doc:"Images whose versions couldn't be read"`
	// Dockarr is a newer release of dockarr itself.
	Dockarr *SelfUpdate `json:"dockarr,omitempty"`
	// SelfLog is the end of the last self-update's log, from the past week.
	SelfLog []string `json:"selfLog,omitempty"`
}

// updateState is the latest check, in memory.
type updateState struct {
	mu        sync.Mutex
	updates   []Update
	errors    []string
	checkedAt time.Time
	self      *SelfUpdate
}

func rollbackKey(id string) string { return "rollback." + id }

const notifiedKey = "updates.notified" // {app: tag} already sent

// Updates returns the latest check and the updates that can be undone.
func (s *Service) Updates(ctx context.Context) Updates {
	s.upd.mu.Lock()
	out := Updates{Updates: slices.Clone(s.upd.updates), Errors: slices.Clone(s.upd.errors), Rollbacks: []Rollback{}, Dockarr: s.upd.self}
	if !s.upd.checkedAt.IsZero() {
		t := s.upd.checkedAt
		out.CheckedAt = &t
	}
	s.upd.mu.Unlock()
	if out.Updates == nil {
		out.Updates = []Update{}
	}
	if out.Errors == nil {
		out.Errors = []string{}
	}
	out.SelfLog = s.selfLog()
	rows, _ := s.store.Settings(ctx)
	for _, r := range rows {
		var rb Rollback
		if strings.HasPrefix(r.Key, "rollback.") && json.Unmarshal([]byte(r.Value), &rb) == nil {
			out.Rollbacks = append(out.Rollbacks, rb)
		}
	}
	return out
}

// checkWithin is how long one app's check may take: LinuxServer's images
// have thousands of tags, listed a page at a time, and the registry may ask
// dockarr to wait between pages.
const checkWithin = 3 * time.Minute

// CheckUpdates reads each app's tags from its registry, keeps what's newer,
// and sends a notification for each version it hasn't sent before.
func (s *Service) CheckUpdates(ctx context.Context) Updates {
	e, err := s.env(ctx)
	if err != nil {
		return s.Updates(ctx)
	}
	arch := s.stack.Paths().Arch
	s.upd.mu.Lock()
	prev := slices.Clone(s.upd.updates)
	s.upd.mu.Unlock()
	var mu sync.Mutex
	var found []Update
	var errs []string
	var failed []store.Event
	var wg sync.WaitGroup
	sem := make(chan struct{}, 2) // registries limit how fast one address asks
	for i := range s.stack.Catalog().Services {
		mf := &s.stack.Catalog().Services[i]
		if !e.on(mf.ID) {
			continue
		}
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			cctx, cancel := context.WithTimeout(ctx, checkWithin)
			defer cancel()
			current := stack.TagOf(mf, e.cfg.Services[mf.ID], arch)
			tags, err := s.registry.Tags(cctx, mf.Image)
			if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
				err = fmt.Errorf("its registry took over %s to list the versions", checkWithin)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, mf.Name+": "+err.Error())
				failed = append(failed, store.Event{App: mf.Name, Kind: store.EventWarning, Message: "Couldn't check for a newer version: " + err.Error()})
				// keep what an earlier check found
				if i := slices.IndexFunc(prev, func(u Update) bool { return u.App == mf.ID }); i >= 0 {
					found = append(found, prev[i])
				}
			} else if latest := version.Latest(current, tags); latest != "" {
				found = append(found, Update{App: mf.ID, Current: current, Latest: latest, Major: version.Major(current, latest)})
			}
		})
	}
	self := s.checkSelf(ctx)
	wg.Wait()
	slices.SortFunc(found, func(a, b Update) int { return strings.Compare(a.App, b.App) })
	slices.Sort(errs)
	// Open while an app's check fails, closed once it works; no notification,
	// as the next check usually works.
	if _, _, err := s.store.SyncEvents(ctx, "updates/check", failed, 24*time.Hour); err != nil {
		slog.Warn("failed update checks not stored", "err", err)
	}
	s.upd.mu.Lock()
	s.upd.updates, s.upd.errors, s.upd.checkedAt, s.upd.self = found, errs, time.Now(), self
	s.upd.mu.Unlock()
	notify := found
	if self != nil {
		notify = append(slices.Clone(found), Update{App: "dockarr", Current: self.Current, Latest: self.Latest})
	}
	s.notifyUpdates(ctx, notify)
	return s.Updates(ctx)
}

// notifyUpdates sends each newly found version once.
func (s *Service) notifyUpdates(ctx context.Context, found []Update) {
	sent := map[string]string{}
	rows, _ := s.store.Settings(ctx)
	for _, r := range rows {
		if r.Key == notifiedKey {
			_ = json.Unmarshal([]byte(r.Value), &sent)
		}
	}
	var lines []string
	apps := false
	for _, u := range found {
		if sent[u.App] == u.Latest {
			continue
		}
		sent[u.App] = u.Latest
		apps = apps || u.App != "dockarr"
		line := fmt.Sprintf("%s: %s → %s", s.AppName(u.App), u.Current, u.Latest)
		lines = append(lines, line)
		e := store.Event{App: s.AppName(u.App), Kind: store.EventUpdate, Source: "updates", Message: "New version: " + u.Current + " → " + u.Latest}
		if _, _, err := s.store.AddEvent(ctx, e, 0); err != nil {
			slog.Warn("update not stored in the event log", "err", err)
		}
	}
	if len(lines) == 0 {
		return
	}
	raw, _ := json.Marshal(sent)
	_ = s.store.SaveSettings(ctx, []store.Setting{{Key: notifiedKey, Value: string(raw)}}, nil)
	how := "\nUpdate dockarr on its Overview or Apps page."
	if apps {
		how = "\nUpdate them on dockarr's Overview or Apps page with Update all, or one at a time on each app's page. dockarr backs each app up first."
	}
	text := strings.Join(lines, "\n") + how
	if err := s.Notify(ctx, notify.Message{Kind: notify.Update, Title: "Updates available", Text: text}); err != nil {
		slog.Warn("notification not sent", "err", err)
	}
}

// RunUpdateChecks looks for newer versions a few minutes after start, then
// every 12 hours, until ctx ends, and downloads them in the background.
func (s *Service) RunUpdateChecks(ctx context.Context) {
	t := time.NewTimer(5 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s.CheckUpdates(ctx)
		s.prepull(ctx)
		t.Reset(checkEvery)
	}
}

// PrepareUpdate reserves moving an app to the newer tag the last check
// found: back up its data, switch the tag and apply it. Any other pending
// change to that app is applied with it.
func (s *Service) PrepareUpdate(id, tag string) (func(context.Context, io.Writer) error, error) {
	s.upd.mu.Lock()
	i := slices.IndexFunc(s.upd.updates, func(u Update) bool { return u.App == id && u.Latest == tag })
	var u Update
	if i >= 0 {
		u = s.upd.updates[i]
	}
	s.upd.mu.Unlock()
	if i < 0 {
		return nil, &InputError{"that isn't an update dockarr found; check for updates again"}
	}
	release, err := s.reserve("updates", "update")
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, w io.Writer) error {
		defer release()
		if err := s.roomFor(ctx, w, s.updateNeed(ctx, []Update{u}), "Updating "+s.AppName(id)); err != nil {
			return err
		}
		if err := s.updateApp(ctx, w, id, tag); err != nil {
			return err
		}
		s.pruneAfterUpdate(ctx, w)
		return nil
	}, nil
}

// updateApp backs up an app's data, moves it to tag and applies it, and
// records how to roll it back.
func (s *Service) updateApp(ctx context.Context, w io.Writer, id, tag string) error {
	e, err := s.env(ctx)
	if err != nil {
		return err
	}
	mf, _ := s.stack.Catalog().Get(id)
	sc := e.cfg.Services[id]
	rb := Rollback{App: id, From: stack.TagOf(mf, sc, s.stack.Paths().Arch), To: tag, Prev: sc.Tag, At: time.Now()}
	if slices.Contains(s.backupApps(e), id) {
		fmt.Fprintln(w, "Backing up its data first, so the update can be rolled back")
		if rb.Backup, err = s.backupApp(ctx, w, id, time.Now().Format(backupStamp)); err != nil {
			return fmt.Errorf("back up first: %w", err)
		}
	}
	fmt.Fprintf(w, "Updating %s from %s to %s\n", mf.Name, rb.From, tag)
	if err := s.switchTag(ctx, w, id, tag); err != nil {
		_ = s.stack.SetTag(ctx, id, sc.Tag)
		return err
	}
	raw, _ := json.Marshal(rb)
	_ = s.store.SaveSettings(ctx, []store.Setting{{Key: rollbackKey(id), Value: string(raw)}}, nil)
	s.upd.mu.Lock()
	s.upd.updates = slices.DeleteFunc(s.upd.updates, func(u Update) bool { return u.App == id })
	s.upd.mu.Unlock()
	return nil
}

// switchTag saves an app's tag and applies the app with it.
func (s *Service) switchTag(ctx context.Context, w io.Writer, id, tag string) error {
	if err := s.stack.SetTag(ctx, id, tag); err != nil {
		return err
	}
	run, err := s.stack.PrepareApply(ctx, []string{id})
	if err != nil {
		return err
	}
	return run(ctx, w)
}

// PrepareRollback reserves undoing an app's last update: its data goes back
// to the backup taken just before it (the current data is backed up first),
// and it returns to the tag it had.
func (s *Service) PrepareRollback(id string) (func(context.Context, io.Writer) error, error) {
	var rb *Rollback
	for _, r := range s.Updates(context.Background()).Rollbacks {
		if r.App == id {
			rb = &r
		}
	}
	mf, ok := s.stack.Catalog().Get(id)
	if rb == nil || !ok {
		return nil, &InputError{"there's no update of " + id + " to roll back"}
	}
	release, err := s.reserve("updates", "rollback")
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, w io.Writer) error {
		defer release()
		if rb.Backup != "" {
			fmt.Fprintln(w, "Backing up the current data first")
			if _, err := s.backupApp(ctx, w, id, time.Now().Format(backupStamp)); err != nil {
				return fmt.Errorf("back up first: %w", err)
			}
			// Restored with the app stopped; it starts again on the old
			// version, which mustn't see the updated data.
			if err := s.restoreApp(ctx, w, mf, rb.Backup, false); err != nil {
				return err
			}
		}
		fmt.Fprintf(w, "Going back from %s to %s\n", rb.To, rb.From)
		if err := s.switchTag(ctx, w, id, rb.Prev); err != nil {
			return err
		}
		return s.store.SaveSettings(ctx, nil, []string{rollbackKey(id)})
	}, nil
}
