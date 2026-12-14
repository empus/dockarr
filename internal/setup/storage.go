package setup

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/store"
)

const (
	// shareSaveEvery is how often the share's usage is written to the
	// database; each day keeps its latest value.
	shareSaveEvery = time.Hour
	historyDays    = 400
	// The forecast is a straight line through the last forecastDays, once
	// they span at least forecastMinDays.
	forecastDays    = 30
	forecastMinDays = 7
	forecastMaxDays = 3650
	shareName       = "Media share"
	// dfTimeout limits reading a disk's usage, so a hung NAS can't stall
	// the self-heal round.
	dfTimeout = 20 * time.Second
)

// shareApps mount the data share at /data; its usage is read inside the
// first one that's running.
var shareApps = []string{"sonarr", "radarr", qbit, sab, "bazarr", "plex", "unpackerr", "tunarr", "qbit_manage"}

// Space is a filesystem's size and use, as df reports it.
type Space struct {
	Total int64 `json:"total" doc:"Bytes"`
	Used  int64 `json:"used" doc:"Bytes"`
	Free  int64 `json:"free" doc:"Bytes the stack can still use"`
}

// Pct is how full it is, as df's Use% (used of used plus free).
func (d Space) Pct() float64 {
	if d.Used+d.Free <= 0 {
		return 0
	}
	return float64(d.Used) * 100 / float64(d.Used+d.Free)
}

// UsagePoint is the share's usage on a day.
type UsagePoint struct {
	Day   time.Time `json:"day" doc:"Midnight UTC"`
	Used  int64     `json:"used" doc:"Bytes"`
	Total int64     `json:"total" doc:"Bytes"`
}

// Storage is the data share, the scratch disk and the system disk, for the
// Storage page and the Overview.
type Storage struct {
	Share      *Space       `json:"share,omitempty" doc:"The data share as the apps see it (with a NAS quota, its size is the quota); absent until an app that uses it runs"`
	Scratch    *Space       `json:"scratch,omitempty" doc:"The scratch disk; absent until qBittorrent or SABnzbd runs"`
	WarnPct    int          `json:"warnPct" doc:"Warn when the share is this full"`
	FullPct    int          `json:"fullPct" doc:"Warn again, urgently, when it's this full"`
	History    []UsagePoint `json:"history" doc:"The share's usage per day, oldest first"`
	DaysToFull *int         `json:"daysToFull,omitempty" doc:"When the share is full at the last 30 days' rate; absent while it isn't growing or there's less than a week of history"`
	CheckedAt  *time.Time   `json:"checkedAt,omitempty" doc:"When the disks were last read"`
	Stuck      *time.Time   `json:"stuck,omitempty" doc:"Since when the share hasn't accepted writes; absent while it does"`
	StuckWhy   string       `json:"stuckWhy,omitempty" doc:"What's wrong with it then: not answering, not mounted, read-only or stale"`
	NAS        *NASStatus   `json:"nas,omitempty" doc:"The NAS, read through its API; absent unless that's set up"`
	System     []SystemDisk `json:"system" doc:"The disks holding dockarr's data and Docker's, read every 10 minutes; empty until first read"`
	SystemUse  *SystemUse   `json:"systemUse,omitempty" doc:"What the apps' images and backups use there"`
}

// diskState is the latest reading, kept between heal rounds.
type diskState struct {
	share, scratch *Space
	at             time.Time
	saved          time.Time            // the share's usage last written to the database
	level          int                  // 0 below the warning, 1 at it, 2 at the full level
	probed         time.Time            // the share's writes last checked (WatchShare)
	stuck          time.Time            // since when the share hasn't taken writes; zero while it does
	misses         int                  // failed write checks in a row
	why            string               // what's wrong with the share while stuck
	remounted      map[string]time.Time // apps last restarted to see the share (share_mount_watch.go)

	// The system disk (system_disk.go).
	dockerRoot string
	system     []SystemDisk
	sysUse     *SystemUse
	sysAt      time.Time // last read
	sysPruned  time.Time // old images last removed because it was full
	sysLevel   int       // 0 below the warning, 1 at it, 2 full
}

// WatchStorage reads the share and scratch disk every heal round, records
// the share's usage once an hour, and tells you when the share gets too full
// and when it's back below the warning level. It watches the system disk
// too (system_disk.go).
func (s *Service) WatchStorage(ctx context.Context, note Note) {
	e, err := s.env(ctx)
	if err != nil {
		return
	}
	share, shareOK := s.shareDisk(ctx, e)
	scratch, scratchOK := s.dfIn(ctx, []string{qbit, sab}, "/scratch")
	now := time.Now()
	s.mu.Lock()
	s.disks.share, s.disks.scratch, s.disks.at = nil, nil, now
	if shareOK {
		s.disks.share = &share
	}
	if scratchOK {
		s.disks.scratch = &scratch
	}
	save := shareOK && now.Sub(s.disks.saved) >= shareSaveEvery
	if save {
		s.disks.saved = now
	}
	s.mu.Unlock()
	if save {
		u := store.ShareUsage{Day: now.UTC().Truncate(24 * time.Hour), Used: share.Used, Total: share.Total}
		if err := s.store.SaveShareUsage(ctx, u); err != nil {
			slog.Warn("save share usage", "err", err)
		}
	}
	if shareOK {
		s.shareAlert(ctx, e, share, note)
	}
	s.watchSystem(ctx, note)
}

// shareAlert tells you once when the share passes the warning level, again
// at the full level, and once it's back below the warning level (by a point,
// so it doesn't flap).
func (s *Service) shareAlert(ctx context.Context, e *env, d Space, note Note) {
	warn, full, ok := shareLevels(e)
	if !ok {
		return
	}
	pct := d.Pct()
	s.mu.Lock()
	was := s.disks.level
	now := was
	switch {
	case pct >= float64(full):
		now = 2
	case pct >= float64(warn):
		now = max(was, 1)
	case pct < float64(warn)-1:
		now = 0
	}
	s.disks.level = now
	s.mu.Unlock()
	switch {
	case now > was:
		at := warn
		if now == 2 {
			at = full
		}
		msg := fmt.Sprintf("Over %d%% full: %s free of %s.", at, formatBytes(d.Free), formatBytes(d.Total))
		if days := s.daysToFull(ctx, d); days != nil {
			msg += fmt.Sprintf(" At the last month's rate it's full in about %d days.", *days)
		}
		more := " Free some space, or give the share more room on the NAS."
		if e.local() {
			more = " Free some space, or move the data folder to a bigger disk."
		}
		note(shareName, msg+more, false)
	case now == 0 && was > 0:
		note(shareName, fmt.Sprintf("Below %d%% full again: %s free.", warn, formatBytes(d.Free)), true)
	}
}

// shareLevels are the warning and full levels, if they make sense.
func shareLevels(e *env) (warn, full int, ok bool) {
	warn, full = e.globalInt("share_warn_pct"), e.globalInt("share_full_pct")
	return warn, full, warn >= 1 && warn < full && full <= 100
}

// Storage returns the latest reading of the disks and the share's history.
func (s *Service) Storage(ctx context.Context) (Storage, error) {
	e, err := s.env(ctx)
	if err != nil {
		return Storage{}, err
	}
	hist, err := s.store.ShareUsageSince(ctx, time.Now().AddDate(0, 0, -historyDays))
	if err != nil {
		return Storage{}, fmt.Errorf("load share history: %w", err)
	}
	s.mu.Lock()
	ds := s.disks
	s.mu.Unlock()
	out := Storage{Share: ds.share, Scratch: ds.scratch, History: make([]UsagePoint, len(hist))}
	out.WarnPct, out.FullPct = e.globalInt("share_warn_pct"), e.globalInt("share_full_pct")
	for i, h := range hist {
		out.History[i] = UsagePoint(h)
	}
	if !ds.at.IsZero() {
		out.CheckedAt = &ds.at
	}
	out.NAS = s.NAS()
	out.System, out.SystemUse = ds.system, ds.sysUse
	if out.System == nil {
		out.System = []SystemDisk{}
	}
	if !ds.stuck.IsZero() {
		out.Stuck, out.StuckWhy = &ds.stuck, ds.why
	}
	if ds.share != nil {
		out.DaysToFull = forecast(hist, ds.share.Free, time.Now())
	}
	return out, nil
}

func (s *Service) daysToFull(ctx context.Context, d Space) *int {
	hist, err := s.store.ShareUsageSince(ctx, time.Now().AddDate(0, 0, -forecastDays))
	if err != nil {
		return nil
	}
	return forecast(hist, d.Free, time.Now())
}

// forecast is how many days until free runs out, at the rate a straight
// line through the last 30 days' usage grows; nil while there's under a
// week of it, it isn't growing, or it's more than ten years away.
func forecast(hist []store.ShareUsage, free int64, now time.Time) *int {
	from := now.AddDate(0, 0, -forecastDays)
	var xs, ys []float64
	for _, h := range hist {
		if !h.Day.Before(from.Truncate(24 * time.Hour)) {
			xs = append(xs, h.Day.Sub(from).Hours()/24)
			ys = append(ys, float64(h.Used))
		}
	}
	if len(xs) < 2 || xs[len(xs)-1]-xs[0] < forecastMinDays {
		return nil
	}
	var mx, my float64
	for i := range xs {
		mx += xs[i]
		my += ys[i]
	}
	mx, my = mx/float64(len(xs)), my/float64(len(ys))
	var num, den float64
	for i := range xs {
		num += (xs[i] - mx) * (ys[i] - my)
		den += (xs[i] - mx) * (xs[i] - mx)
	}
	if den == 0 || num <= 0 {
		return nil
	}
	days := math.Ceil(float64(free) / (num / den))
	if days > forecastMaxDays {
		return nil
	}
	n := int(days)
	return &n
}

// shareDisk reads the share as the apps see it. On a Mac the share is a
// local folder, so it can be read before any app runs.
func (s *Service) shareDisk(ctx context.Context, e *env) (Space, bool) {
	if d, ok := s.dfIn(ctx, shareApps, "/data"); ok {
		return d, true
	}
	if !s.mac() {
		return Space{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, dfTimeout)
	defer cancel()
	out, err := s.machine.Shell(ctx, nil, "df -Pk "+host.Quote(e.global("data_dir"))+" | tail -1")
	if err != nil {
		return Space{}, false
	}
	return readDF(out)
}

// dfIn reads a folder's filesystem inside the first of the containers that
// is running.
func (s *Service) dfIn(ctx context.Context, containers []string, dir string) (Space, bool) {
	for _, id := range containers {
		ctx, cancel := context.WithTimeout(ctx, dfTimeout)
		out, err := host.Exec(ctx, s.docker, nil, s.stack.Container(id), "df", "-Pk", dir)
		cancel()
		if err != nil {
			continue // not running, or not deployed
		}
		ls := strings.Split(strings.TrimSpace(out), "\n")
		if d, ok := readDF(ls[len(ls)-1]); ok && d.Total > 0 {
			return d, true
		}
	}
	return Space{}, false
}

// readDF reads a `df -Pk` data line.
func readDF(line string) (Space, bool) {
	f := strings.Fields(strings.TrimSpace(line))
	if len(f) < 6 {
		return Space{}, false
	}
	var n [3]int64
	for i := range n {
		v, err := strconv.ParseInt(f[i+1], 10, 64)
		if err != nil {
			return Space{}, false
		}
		n[i] = v * 1024
	}
	return Space{Total: n[0], Used: n[1], Free: n[2]}, true
}

// formatBytes is a size for people, in decimal units like the NAS shows.
func formatBytes(b int64) string {
	const unit = 1000
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "kMGTP"[exp])
}
