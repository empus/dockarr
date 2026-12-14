package downloads

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/empus/dockarr/internal/wiring"
)

// sab reads SABnzbd's API, which takes everything as query parameters.
type sab struct{ hc *http.Client }

func (s sab) call(ctx context.Context, a wiring.Access, q url.Values, out any) error {
	q.Set("apikey", a.Key)
	q.Set("output", "json")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.Base+"/api?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := do(s.hc, "SABnzbd", req, &raw); err != nil {
		return err
	}
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &e) == nil && e.Error != "" {
		return fmt.Errorf("SABnzbd: %s", e.Error)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

type sabQueue struct {
	Queue struct {
		Paused   bool        `json:"paused"`
		KBPerSec string      `json:"kbpersec"`
		Free     json.Number `json:"diskspace1"` // GB free for the download folder
		Slots    []struct {
			ID         string `json:"nzo_id"`
			Filename   string `json:"filename"`
			Status     string `json:"status"`
			MB         string `json:"mb"`
			MBLeft     string `json:"mbleft"`
			Percentage string `json:"percentage"`
			TimeLeft   string `json:"timeleft"`
			Cat        string `json:"cat"`
		} `json:"slots"`
	} `json:"queue"`
}

type sabHistory struct {
	History struct {
		Slots []struct {
			ID          string `json:"nzo_id"`
			Name        string `json:"name"`
			Status      string `json:"status"`
			Bytes       int64  `json:"bytes"`
			FailMessage string `json:"fail_message"`
			ActionLine  string `json:"action_line"`
			Category    string `json:"category"`
			Completed   int64  `json:"completed"`
		} `json:"slots"`
	} `json:"history"`
}

const mib = 1 << 20

// items reads the queue and the latest history: downloads waiting or in
// progress, then ones being verified or unpacked, or just finished.
func (s sab) items(ctx context.Context, a wiring.Access) (DownloadClient, []Download, error) {
	c := DownloadClient{ID: Sab, Name: "SABnzbd", VPN: a.VPN}
	var q sabQueue
	if err := s.call(ctx, a, url.Values{"mode": {"queue"}}, &q); err != nil {
		return c, nil, err
	}
	var h sabHistory
	if err := s.call(ctx, a, url.Values{"mode": {"history"}, "limit": {"20"}}, &h); err != nil {
		return c, nil, err
	}
	kb, _ := strconv.ParseFloat(q.Queue.KBPerSec, 64)
	c.Down, c.Paused = int64(kb*1024), q.Queue.Paused
	if c.Paused {
		c.PauseReason = s.pauseReason(ctx, a, q.Queue.Free)
	}
	var items []Download
	for _, sl := range q.Queue.Slots {
		mb, _ := strconv.ParseFloat(sl.MB, 64)
		left, _ := strconv.ParseFloat(sl.MBLeft, 64)
		it := Download{ID: sl.ID, Client: Sab, Name: sl.Filename, State: sabState(sl.Status, q.Queue.Paused), Status: sl.Status,
			Size: int64(mb * mib), Done: int64((mb - left) * mib), ETA: clock(sl.TimeLeft), Category: sl.Cat, Live: true}
		if mb > 0 {
			it.Progress = (mb - left) / mb
		}
		if it.State == Downloading && !speedGiven(items) {
			it.Down = c.Down // SABnzbd downloads one job at a time and reports the queue's speed
		}
		if it.State != Downloading && it.State != Queued {
			it.ETA = -1
		}
		items = append(items, it)
	}
	for _, sl := range h.History.Slots {
		it := Download{ID: sl.ID, Client: Sab, Name: sl.Name, State: sabHistoryState(sl.Status), Status: sl.Status,
			Message: cmp.Or(sl.FailMessage, sl.ActionLine), Size: sl.Bytes, Done: sl.Bytes, Progress: 1, ETA: -1,
			Category: sl.Category, Added: sl.Completed, Live: true}
		items = append(items, it)
	}
	return c, items, nil
}

// pauseReason says why SABnzbd's queue is paused when it paused itself for
// lack of space in its download folder, which it never resumes from by
// itself; self-heal does (wiring/sab_heal.go).
func (s sab) pauseReason(ctx context.Context, a wiring.Access, free json.Number) string {
	var w struct {
		Warnings []wiring.SabWarning `json:"warnings"`
	}
	if s.call(ctx, a, url.Values{"mode": {"warnings"}}, &w) != nil {
		return ""
	}
	at, ok := wiring.SpacePause(w.Warnings)
	if !ok {
		return ""
	}
	gb, _ := free.Float64()
	return fmt.Sprintf("SABnzbd paused itself at %s: its download folder ran low on space (%.1f GB free now). dockarr resumes it once there's room again.", at.Format("15:04"), gb)
}

func speedGiven(items []Download) bool {
	for _, it := range items {
		if it.Down > 0 {
			return true
		}
	}
	return false
}

func sabState(status string, paused bool) string {
	switch {
	case status == "Paused" || paused && status != "Downloading":
		return Paused
	case status == "Downloading":
		if paused {
			return Paused
		}
		return Downloading
	case status == "Checking":
		return Checking
	}
	return Queued // Queued, Fetching, Grabbing, Propagating
}

func sabHistoryState(status string) string {
	switch status {
	case "Completed":
		return Done
	case "Failed":
		return Failed
	}
	return Processing // Queued (for post-processing), QuickCheck, Verifying, Repairing, Extracting, Moving, Running
}

// clock parses SABnzbd's time left, e.g. 0:02:20, or 1:02:03:04 with days
// first, into seconds; -1 when it can't.
func clock(s string) int64 {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 4 {
		return -1
	}
	units := []int64{86400, 3600, 60, 1}[4-len(parts):]
	var total int64
	for i, p := range parts {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return -1
		}
		total += n * units[i]
	}
	return total
}

// pause pauses or resumes one job.
func (s sab) pause(ctx context.Context, a wiring.Access, id string, pause bool) error {
	name := "resume"
	if pause {
		name = "pause"
	}
	return s.call(ctx, a, url.Values{"mode": {"queue"}, "name": {name}, "value": {id}}, nil)
}

// remove deletes a job and the files it downloaded so far: from the queue,
// or for a failed job, from the history.
func (s sab) remove(ctx context.Context, a wiring.Access, id string, failed bool) error {
	mode := "queue"
	if failed {
		mode = "history"
	}
	return s.call(ctx, a, url.Values{"mode": {mode}, "name": {"delete"}, "value": {id}, "del_files": {"1"}}, nil)
}
