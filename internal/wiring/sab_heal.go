package wiring

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// SABnzbd pauses its whole queue when its download folder runs low on space
// ("Too little diskspace forcing PAUSE") and never resumes by itself, so a
// pause in the night stops downloads until someone notices. And it keeps
// its old download folder while any job is queued, so an install from
// before dockarr moved it to the scratch disk keeps downloading to the
// system disk. The self-heal job fixes both.

const (
	sabRoom      = 5 << 30          // free space beyond SABnzbd's own limit before resuming
	sabSpaceSeen = 12 * time.Hour   // how recent a low-space warning must be to count
	sabEvery     = time.Hour        // at most one resume, and one folder change attempt, per hour
	sabLowSpace  = "diskspace"      // in SABnzbd's low-space warning
	sabDiskFull  = "disk full"      // in its warning when a write fails
	gib          = float64(1 << 30) // bytes in SABnzbd's GB
)

// sabNow is SABnzbd's API without waiting for it to start.
func (r *run) sabNow() (sabAPI, error) {
	base, err := r.locate(sabnzbd)
	if err != nil {
		return sabAPI{}, err
	}
	key, err := r.sabKey()
	return sabAPI{http: r.HTTP, base: base, key: key}, err
}

// SpacePause returns when SABnzbd last paused itself for lack of space, if
// that was within the last 12 hours.
func SpacePause(warnings []SabWarning) (time.Time, bool) {
	var at int64
	for _, w := range warnings {
		t := strings.ToLower(w.Text)
		if (strings.Contains(t, sabLowSpace) || strings.Contains(t, sabDiskFull)) && w.Time > at {
			at = w.Time
		}
	}
	when := time.Unix(at, 0)
	return when, at > 0 && time.Since(when) < sabSpaceSeen
}

// SabWarning is one of SABnzbd's warnings.
type SabWarning struct {
	Text string `json:"text"`
	Type string `json:"type"`
	Time int64  `json:"time"`
}

// healSab resumes SABnzbd's queue when SABnzbd paused it for lack of space
// and there's room again, and moves its download folder to the scratch disk
// once its queue is empty.
func (r *run) healSab(ctx context.Context, note func(string, string, bool)) {
	s, err := r.sabNow()
	if err != nil {
		return
	}
	var q struct {
		Queue struct {
			Paused bool        `json:"paused"`
			Free   json.Number `json:"diskspace1"` // GB free for the download folder
		} `json:"queue"`
	}
	if s.call(ctx, url.Values{"mode": {"queue"}, "limit": {"1"}}, &q) != nil {
		return
	}
	var cfg sabConfig
	if s.call(ctx, url.Values{"mode": {"get_config"}, "section": {"misc"}}, &cfg) != nil {
		return
	}
	misc := cfg.Config.Misc
	h := &r.healed
	if !q.Queue.Paused {
		h.mu.Lock()
		h.sabRunning = time.Now()
		h.mu.Unlock()
		r.moveSabFolder(ctx, s, misc.DownloadDir, note)
		return
	}
	var w struct {
		Warnings []SabWarning `json:"warnings"`
	}
	if s.call(ctx, url.Values{"mode": {"warnings"}}, &w) != nil {
		return
	}
	at, ok := SpacePause(w.Warnings)
	h.mu.Lock()
	running := h.sabRunning
	h.mu.Unlock()
	if !ok || at.Before(running.Add(-time.Minute)) {
		return // paused some other way, e.g. by hand after the last low-space pause
	}
	free, _ := q.Queue.Free.Float64()
	need := float64(sabSize(misc.DownloadFree)+sabRoom) / gib
	where := "its download folder " + misc.DownloadDir
	if free < need {
		note("SABnzbd", fmt.Sprintf("Paused itself: too little space in %s. dockarr resumes it once %.1f GB is free there.", where, need), false)
		return
	}
	if !h.due("sabnzbd/resume", sabEvery) {
		return
	}
	if err := s.call(ctx, url.Values{"mode": {"resume"}}, nil); err != nil {
		note("SABnzbd", "Paused itself for lack of space, and resuming it failed: "+reason(err), false)
		return
	}
	note("SABnzbd", fmt.Sprintf("Had paused itself at %s for lack of space in %s. It has %.0f GB free again, so dockarr resumed it.", at.Format("15:04"), where, free), true)
}

// moveSabFolder points SABnzbd's download folder at the scratch disk when it
// kept its old one because jobs were queued, as soon as none are (checked
// every round; tried at most hourly, as a failed change means the folder
// isn't ready).
func (r *run) moveSabFolder(ctx context.Context, s sabAPI, dir string, note func(string, string, bool)) {
	if dir == sabIncomplete {
		return
	}
	if n, err := sabBusy(ctx, s); err != nil || n > 0 || !r.healed.due("sabnzbd/folder", sabEvery) {
		return
	}
	if s.set(ctx, "misc", "keyword", "download_dir", "value", sabIncomplete) != nil {
		return
	}
	var cfg sabConfig
	if s.call(ctx, url.Values{"mode": {"get_config"}, "section": {"misc"}}, &cfg) != nil || cfg.Config.Misc.DownloadDir != sabIncomplete {
		return // it kept the old folder: the scratch folder isn't ready; the Usenet step's checks say so
	}
	note("SABnzbd", fmt.Sprintf("SABnzbd now downloads to %s on the scratch disk instead of %s. It couldn't switch until its queue was empty; no files were moved.", sabIncomplete, dir), true)
}

// sabSize reads a SABnzbd size setting such as "500M" or "2G" as bytes.
func sabSize(v string) int64 {
	v = strings.ToUpper(strings.TrimSpace(v))
	mult := int64(1)
	if v != "" {
		if i := strings.IndexByte("KMGT", v[len(v)-1]); i >= 0 {
			mult = int64(1) << (10 * (i + 1))
			v = v[:len(v)-1]
		}
	}
	n, _ := strconv.ParseFloat(v, 64)
	return int64(n * float64(mult))
}
