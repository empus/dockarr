package heal

import (
	"context"
	"strings"

	"github.com/empus/dockarr/internal/downloads"
	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/setup"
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

// clearImported stops Sonarr and Radarr retrying imports of downloads that
// are already in the library and whose folder is gone (see
// downloads.ClearImported), and records each as a repair.
func (j *Job) clearImported(ctx context.Context) {
	done, _ := j.dl.ClearImported(ctx) // a failure is retried next round
	for _, d := range done {
		j.note(arrName[d.App], "Stopped retrying the import of "+d.Release+": "+d.Title+
			" is already in the library and the download's folder is gone. The download client was left alone.", true)
	}
}
