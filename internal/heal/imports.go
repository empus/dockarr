package heal

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/downloads"
	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/store"
)

// Downloads is what self-heal uses of the Downloads hub.
type Downloads interface {
	setup.Downloads
	Stuck(ctx context.Context) ([]downloads.Stuck, error)
	ClearImported(ctx context.Context) ([]downloads.Imported, error)
}

var arrName = map[string]string{downloads.Sonarr: "Sonarr", downloads.Radarr: "Radarr"}

// watchImports sends one notification for each download Sonarr or Radarr
// starts holding for a manual import (a release matched only by ID, for
// example), which the Downloads page can import or reject.
func (j *Job) watchImports(ctx context.Context) {
	stuck, err := j.dl.Stuck(ctx)
	if err != nil {
		return // the apps' own health is watched elsewhere; try next round
	}
	held := map[string]bool{}
	var fresh []downloads.Stuck
	j.mu.Lock()
	for _, s := range stuck {
		held[s.ID] = true
		if !j.held[s.ID] {
			fresh = append(fresh, s)
		}
	}
	j.held = held
	j.mu.Unlock()
	if j.notify == nil {
		return
	}
	for _, s := range fresh {
		text := []string{s.Title + " needs you to import it, or reject the release.", "Release: " + s.Release}
		if len(s.Messages) > 0 {
			text = append(text, s.Messages[0])
		}
		text = append(text, "Open Downloads in dockarr to decide.")
		go j.send(notify.Message{Kind: notify.Problem, Title: arrName[s.App], Text: strings.Join(text, "\n"), Topic: notify.TopicDownloads})
	}
}

// clearedKey keeps the downloads dockarr took off Sonarr's or Radarr's
// queue, by app and download ID, with the day it did, for clearedFor.
const (
	clearedKey = "heal.cleared"
	clearedFor = 180 * 24 * time.Hour
)

// clearImported stops Sonarr and Radarr retrying imports of downloads that
// are already in the library and whose folder is gone (see
// downloads.ClearImported), and records each as a repair. Clearing one
// should stick; one that comes back (the app found it again after a
// restart) is reported as a problem, with how to stop it.
func (j *Job) clearImported(ctx context.Context) {
	done, _ := j.dl.ClearImported(ctx) // a failure is retried next round
	if len(done) == 0 {
		return
	}
	now := time.Now()
	cleared := j.cleared(ctx, now)
	for _, d := range done {
		key := d.App + "/" + d.ID
		app := arrName[d.App]
		if day, ok := cleared[key]; ok {
			j.cameBack(app, fmt.Sprintf("%s came back to its queue after dockarr cleared it on %s: %s is already in the library, "+
				"but %s doesn't remember importing it, so it finds the download again when it restarts. dockarr cleared it again. "+
				"To stop it coming back, delete it from %s (its folder is already gone).", d.Release, day, d.Title, app, clientOf(d.Client)))
			continue
		}
		cleared[key] = now.Format(time.DateOnly)
		j.note(app, "Stopped retrying the import of "+d.Release+": "+d.Title+
			" is already in the library and the download's folder is gone. The download client was left alone.", true)
	}
	j.saveCleared(ctx, cleared)
}

// cameBack reports a download that came back after dockarr cleared it. It
// stays open on the Events page until it's dismissed there: nothing dockarr
// sees says it's over, so unlike other problems, Sonarr or Radarr working
// again doesn't close it.
func (j *Job) cameBack(app, msg string) {
	slog.Info("self-heal", "app", app, "ok", false, "message", msg)
	j.mu.Lock()
	j.record(app, msg, false)
	j.mu.Unlock()
	j.keep(app, store.EventProblem, msg, false)
	if j.notify != nil {
		go j.send(notify.Message{Kind: notify.Problem, Title: app, Text: msg, Topic: notify.TopicDownloads})
	}
}

// clientOf names where a download client keeps finished downloads.
func clientOf(client string) string {
	if client == downloads.Qbit {
		return "qBittorrent"
	}
	return "SABnzbd's history"
}

// cleared reads the downloads dockarr cleared within clearedFor.
func (j *Job) cleared(ctx context.Context, now time.Time) map[string]string {
	out := map[string]string{}
	if j.store == nil {
		return out
	}
	all, err := j.store.Settings(ctx)
	if err != nil {
		return out
	}
	for _, st := range all {
		if st.Key == clearedKey {
			_ = json.Unmarshal([]byte(st.Value), &out) // unreadable: start afresh
		}
	}
	for k, day := range out {
		if t, err := time.Parse(time.DateOnly, day); err != nil || now.Sub(t) > clearedFor {
			delete(out, k)
		}
	}
	return out
}

func (j *Job) saveCleared(ctx context.Context, cleared map[string]string) {
	if j.store == nil {
		return
	}
	b, _ := json.Marshal(cleared)
	if err := j.store.SaveSettings(ctx, []store.Setting{{Key: clearedKey, Value: string(b)}}, nil); err != nil {
		slog.Warn("cleared downloads not stored", "err", err)
	}
}
