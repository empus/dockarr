package setup

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/host"
)

// The system disk holds what the stack needs to run: dockarr's data (each
// app's data and the backups) and Docker's images and containers. When it
// fills, apps stop writing their databases and updates fail, so dockarr
// watches it like the share: it removes old app images by itself, and tells
// you, with what's using the space, when that isn't enough.

const (
	sysWarnPct = 85
	sysFullPct = 95
	sysMinFree = 3 << 30          // under this free counts as full, however big the disk
	sysSpare   = 2 << 30          // left free after a backup or an update
	sysEvery   = 10 * time.Minute // how often it's read while it isn't filling
	sysPrune   = time.Hour        // how often old images are removed while it's full
	holdData   = "dockarr's data"
	holdDocker = "Docker"
	systemName = "System disk"
)

// SystemDisk is a filesystem holding dockarr's data or Docker's.
type SystemDisk struct {
	Space
	Mount string   `json:"mount" doc:"Where it's mounted on the host"`
	Holds []string `json:"holds" doc:"What's on it: dockarr's data (the apps' data and backups), Docker (images and containers)"`
}

// SystemUse is what dockarr put on the system disk.
type SystemUse struct {
	Images    int64 `json:"images" doc:"Bytes of the stack's and dockarr's images"`
	OldImages int64 `json:"oldImages" doc:"Bytes of those that are old versions, which Free up space removes"`
	Backups   int64 `json:"backups" doc:"Bytes of backups on this server"`
	WarnPct   int   `json:"warnPct"`
	FullPct   int   `json:"fullPct"`
}

func (d SystemDisk) level() int {
	switch pct := d.Pct(); {
	case pct >= sysFullPct || d.Free < sysMinFree:
		return 2
	case pct >= sysWarnPct:
		return 1
	}
	return 0
}

// readSystem reads the filesystems under dockarr's data and Docker's.
// Docker Desktop keeps its data in a VM, so on a Mac only dockarr's is read.
func (s *Service) readSystem(ctx context.Context) ([]SystemDisk, error) {
	paths := [][2]string{{holdData, s.stack.Paths().HostAppData}}
	if !s.mac() {
		if root := s.dockerRoot(ctx); root != "" {
			paths = append(paths, [2]string{holdDocker, root})
		}
	}
	var script strings.Builder
	for _, p := range paths {
		fmt.Fprintf(&script, "df -Pk %s | tail -1\n", host.Quote(p[1]))
	}
	ctx, cancel := context.WithTimeout(ctx, dfTimeout)
	defer cancel()
	out, err := s.machine.Shell(ctx, nil, script.String())
	if err != nil {
		return nil, fmt.Errorf("read the system disk: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var disks []SystemDisk
	for i, line := range lines {
		sp, ok := readDF(line)
		f := strings.Fields(line)
		if !ok || i >= len(paths) || len(f) < 6 {
			continue
		}
		mount := strings.Join(f[5:], " ")
		if j := slices.IndexFunc(disks, func(d SystemDisk) bool { return d.Mount == mount }); j >= 0 {
			disks[j].Holds = append(disks[j].Holds, paths[i][0])
			continue
		}
		disks = append(disks, SystemDisk{Space: sp, Mount: mount, Holds: []string{paths[i][0]}})
	}
	if len(disks) == 0 {
		return nil, fmt.Errorf("read the system disk: df said %q", strings.TrimSpace(out))
	}
	return disks, nil
}

// dockerRoot is where Docker keeps its images on the host, read once.
func (s *Service) dockerRoot(ctx context.Context) string {
	s.mu.Lock()
	root := s.disks.dockerRoot
	s.mu.Unlock()
	if root != "" {
		return root
	}
	out, err := s.docker.Run(ctx, nil, "info", "--format", "{{.DockerRootDir}}")
	if root = strings.TrimSpace(out); err != nil || !strings.HasPrefix(root, "/") {
		return ""
	}
	s.mu.Lock()
	s.disks.dockerRoot = root
	s.mu.Unlock()
	return root
}

// systemUse adds up the images and backups dockarr put there.
func (s *Service) systemUse(ctx context.Context) *SystemUse {
	u := &SystemUse{WarnPct: sysWarnPct, FullPct: sysFullPct}
	if all, err := s.images(ctx); err == nil {
		keep, _ := s.keptImages(ctx)
		seen := map[string]bool{}
		for _, i := range all {
			if _, ours := keep[i.repo]; (ours || i.repo == SelfImage) && !seen[i.id] {
				seen[i.id] = true
				u.Images += i.size
			}
		}
		if old, err := s.oldImages(ctx, all); err == nil {
			for _, i := range old {
				u.OldImages += i.size
			}
		}
	}
	if list, err := s.Backups(); err == nil {
		for _, b := range list {
			u.Backups += b.Size
		}
	}
	return u
}

// watchSystem reads the system disk every 10 minutes (every round while
// it's filling). Past 85% it removes old app images by itself, at most
// hourly; if it's still past it, it tells you what's using the space, and
// again when it's back.
func (s *Service) watchSystem(ctx context.Context, note Note) {
	s.mu.Lock()
	was := s.disks.sysLevel
	due := was > 0 || time.Since(s.disks.sysAt) >= sysEvery
	s.mu.Unlock()
	if !due {
		return
	}
	disks, err := s.readSystem(ctx)
	if err != nil {
		slog.Debug("system disk", "err", err)
		return
	}
	level := maxLevel(disks)
	if level > 0 && s.sysPruneDue() {
		if freed, _ := s.PruneImages(ctx, io.Discard); freed > 0 {
			note(systemName, fmt.Sprintf("Over %d%% full, so dockarr removed old versions of the apps' images: %s freed.", sysWarnPct, formatBytes(freed)), true)
			if d, err := s.readSystem(ctx); err == nil {
				disks, level = d, maxLevel(d)
			}
		}
	}
	use := s.systemUse(ctx)
	s.mu.Lock()
	s.disks.system, s.disks.sysUse, s.disks.sysAt = disks, use, time.Now()
	if level == 0 && was > 0 && slices.ContainsFunc(disks, func(d SystemDisk) bool { return d.Pct() >= sysWarnPct-1 }) {
		level = was // over only a point below the warning level, so it doesn't flap
	}
	s.disks.sysLevel = level
	s.mu.Unlock()
	switch {
	case level > was:
		note(systemName, systemFull(disks, use), false)
	case level == 0 && was > 0:
		note(systemName, fmt.Sprintf("Below %d%% full again: %s.", sysWarnPct, freeText(disks)), true)
	}
}

func maxLevel(disks []SystemDisk) int {
	l := 0
	for _, d := range disks {
		l = max(l, d.level())
	}
	return l
}

func (s *Service) sysPruneDue() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.disks.sysPruned) < sysPrune {
		return false
	}
	s.disks.sysPruned = time.Now()
	return true
}

func freeText(disks []SystemDisk) string {
	var parts []string
	for _, d := range disks {
		parts = append(parts, fmt.Sprintf("%s free on %s", formatBytes(d.Free), d.Mount))
	}
	return strings.Join(parts, ", ")
}

// systemFull says how full the system disk is and what's using it.
func systemFull(disks []SystemDisk, u *SystemUse) string {
	var b strings.Builder
	for _, d := range disks {
		if d.level() > 0 {
			fmt.Fprintf(&b, "%s (%s) is %.0f%% full: %s free of %s. ", d.Mount, strings.Join(d.Holds, " and "), d.Pct(), formatBytes(d.Free), formatBytes(d.Total))
		}
	}
	fmt.Fprintf(&b, "The apps' images use %s and backups %s; the rest is the apps' data, and anything else on the disk. ", formatBytes(u.Images), formatBytes(u.Backups))
	b.WriteString("Apps can't save their data when it's full. Free up space on the Storage page, keep fewer backups (Settings → Backups), or give the disk more room.")
	return b.String()
}

// roomFor checks the system disk has room for what's about to be written
// (bytes per holdData or holdDocker), with 2 GB to spare, removing old app
// images first when it hasn't. A disk it can't read doesn't stop the work.
func (s *Service) roomFor(ctx context.Context, w io.Writer, need map[string]int64, doing string) error {
	short := func(disks []SystemDisk) string {
		for _, d := range disks {
			var n int64
			for _, h := range d.Holds {
				n += need[h]
			}
			if n > 0 && d.Free-n < sysSpare {
				return fmt.Sprintf("%s needs about %s free on %s (%s), and it has %s", doing, formatBytes(n+sysSpare), d.Mount, strings.Join(d.Holds, " and "), formatBytes(d.Free))
			}
		}
		return ""
	}
	var total int64
	for _, n := range need {
		total += n
	}
	if total == 0 {
		return nil // nothing to go by, e.g. the first backup
	}
	disks, err := s.readSystem(ctx)
	if err != nil {
		slog.Warn("free space not checked", "doing", doing, "err", err)
		return nil
	}
	if short(disks) == "" {
		return nil
	}
	fmt.Fprintln(w, "Low on space on the system disk: removing old versions of the apps' images first")
	if freed, err := s.PruneImages(ctx, w); err == nil && freed > 0 {
		fmt.Fprintf(w, "  %s freed\n", formatBytes(freed))
		if disks, err = s.readSystem(ctx); err != nil {
			return nil
		}
	}
	if msg := short(disks); msg != "" {
		return &InputError{msg + ". Free up space on the Storage page, keep fewer backups (Settings → Backups), or give the disk more room"}
	}
	return nil
}

// backupNeed estimates a backup's size from each app's newest one.
func (s *Service) backupNeed(apps []string) int64 {
	list, err := s.Backups()
	if err != nil {
		return 0
	}
	var n int64
	seen := map[string]bool{}
	for _, b := range list { // newest first
		if !seen[b.App] && (len(apps) == 0 || slices.Contains(apps, b.App)) {
			seen[b.App] = true
			n += b.Size
		}
	}
	return n
}

// updateNeed estimates what updating apps writes: their backups, and each
// new image not yet downloaded, taken as the size of the one it replaces.
func (s *Service) updateNeed(ctx context.Context, list []Update) map[string]int64 {
	apps := make([]string, len(list))
	var images int64
	all, _ := s.images(ctx)
	for i, u := range list {
		apps[i] = u.App
		mf, _ := s.stack.Catalog().Get(u.App)
		if _, ok := imageSize(all, mf.Image, u.Latest); !ok {
			n, _ := imageSize(all, mf.Image, u.Current)
			images += n
		}
	}
	return map[string]int64{holdData: s.backupNeed(apps), holdDocker: images}
}

// PrepareFreeSpace reserves removing old versions of the apps' images.
func (s *Service) PrepareFreeSpace() (func(context.Context, io.Writer) error, error) {
	release, err := s.reserve("storage", "free-space")
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, w io.Writer) error {
		defer release()
		fmt.Fprintln(w, "Removing old versions of the apps' images")
		freed, err := s.PruneImages(ctx, w)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "%s freed.\n", formatBytes(freed))
		s.mu.Lock()
		s.disks.sysAt = time.Time{} // read it again next round
		s.mu.Unlock()
		return nil
	}, nil
}
