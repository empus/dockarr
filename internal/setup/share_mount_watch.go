package setup

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/host"
)

// Besides hanging, a NAS share fails in ways a write check alone misses or
// can't explain: it isn't mounted (after a reboot with the NAS down, Docker
// starts the apps anyway, writing into the empty folder on the system disk),
// it went read-only, or its NFS handle went stale. And an app that started
// before the share was mounted keeps seeing the folder underneath until
// it's restarted.

const (
	// appRemountEvery is how often one app is restarted to see the share.
	appRemountEvery = time.Hour
	shareSettings   = "Settings → Media share"
)

// shareFault says what's wrong with the share in a write check's error, and
// whether that's certain from one check.
func shareFault(err error, dir string) (why string, certain bool) {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "read-only file system"):
		return fmt.Sprintf("Read-only: the share at %s refuses writes, so the NAS or the mount has made it read-only (the NAS's logs, or dmesg on this machine, say why). Once that's fixed, use Mount in %s to mount it again.", dir, shareSettings), true
	case strings.Contains(msg, "stale file handle"):
		return fmt.Sprintf("Stale: the share at %s answers \"stale file handle\", which happens when the NAS restarts or its export changes. Use Mount in %s to mount it again.", dir, shareSettings), true
	}
	return "", false
}

// shareUnmounted says when nothing is mounted at the data folder, with media
// on a NAS. A folder that can't be read says nothing.
func (s *Service) shareUnmounted(ctx context.Context, e *env) string {
	if e.local() {
		return ""
	}
	dir := e.global("data_dir")
	ctx, cancel := context.WithTimeout(ctx, dfTimeout)
	defer cancel()
	src, _, _, err := s.shareMount(ctx, nil, dir)
	if err != nil || src != "" {
		return ""
	}
	return fmt.Sprintf("Not mounted: nothing is mounted at %s, so the apps write to the system disk instead of the NAS. Use Mount in %s, and dockarr restarts the apps that use it.", dir, shareSettings)
}

// remountApps restarts the running apps that see a different filesystem at
// /data than the one mounted at the data folder: they started before the
// share was mounted, and write to the folder underneath. Linux only; each
// app at most hourly.
func (s *Service) remountApps(ctx context.Context, e *env, note Note) {
	if s.mac() || e.local() {
		return
	}
	dir := e.global("data_dir")
	ctx, cancel := context.WithTimeout(ctx, dfTimeout)
	defer cancel()
	out, err := s.machine.Shell(ctx, nil, "awk -v t="+host.Quote(dir)+" '$2 == t {found=1} END {exit !found}' /proc/self/mounts && df -Pk "+host.Quote(dir)+" | tail -1")
	if err != nil {
		return // not mounted: shareUnmounted says so
	}
	want, ok := readDF(out)
	if !ok {
		return
	}
	for _, id := range shareApps {
		if s.isHeld(id) {
			continue
		}
		got, ok := s.dfIn(ctx, []string{id}, "/data")
		if !ok || sameDisk(got, want) || !s.remountDue(id) {
			continue
		}
		name := s.AppName(id)
		if _, err := s.docker.Run(ctx, nil, "restart", s.stack.Container(id)); err != nil {
			note(name, fmt.Sprintf("It sees the folder under %s instead of the share, as it started before the share was mounted, and restarting it failed: %v. Restart it on its app page.", dir, err), false)
			continue
		}
		note(name, fmt.Sprintf("It saw the folder under %s instead of the share, as it started before the share was mounted, so dockarr restarted it.", dir), true)
	}
}

// sameDisk reports whether two readings are of the same filesystem: the
// same size, within a percent for quotas read a moment apart.
func sameDisk(a, b Space) bool {
	if b.Total == 0 {
		return true
	}
	return math.Abs(float64(a.Total-b.Total)) <= 0.01*float64(b.Total)
}

func (s *Service) remountDue(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.disks.remounted == nil {
		s.disks.remounted = map[string]time.Time{}
	}
	if time.Since(s.disks.remounted[id]) < appRemountEvery {
		return false
	}
	s.disks.remounted[id] = time.Now()
	return true
}
