package wiring

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/aymanbagabas/go-udiff"
)

// ConfigChange is a config file dockarr writes into an app's folder when it
// connects the apps, and how connecting them would change it.
type ConfigChange struct {
	App  string `json:"app" doc:"The app the file belongs to"`
	File string `json:"file" doc:"The file, relative to the app's data folder"`
	Diff string `json:"diff" doc:"Unified diff from what dockarr last wrote to what it would write now"`
}

// lastWritten is where dockarr keeps a copy of a config file as it wrote it.
// The app may rewrite the file itself (qbit_manage adds its defaults), so
// changes are shown against this copy.
func lastWritten(file string) string {
	return filepath.Join(filepath.Dir(file), ".dockarr-"+filepath.Base(file))
}

// ConfigChanges lists the config files that connecting the apps would
// change, as diffs. Only reads: nothing is written and no app is called.
func (w *Wirer) ConfigChanges(ctx context.Context, folders Folders) ([]ConfigChange, error) {
	cfg, err := w.Stack.Config(ctx)
	if err != nil {
		return nil, err
	}
	r := &run{w, cfg, w.onNetwork.Load(), folders}
	var out []ConfigChange
	if sc := cfg.Services["qbit_manage"]; sc != nil && sc.Enabled {
		file, content, _, err := r.qbitManageFile(ctx)
		if err != nil {
			return nil, err
		}
		if d := fileDiff(file, content); d != "" {
			out = append(out, ConfigChange{App: "qbit_manage", File: filepath.Base(file), Diff: d})
		}
	}
	return out, nil
}

// fileDiff is the diff from the copy dockarr last wrote of file (or the file
// itself, before there's a copy) to content, ignoring the settings mark on
// the first line. Empty when nothing would change or there's no file yet.
func fileDiff(file, content string) string {
	old, err := os.ReadFile(lastWritten(file))
	if err != nil {
		if old, err = os.ReadFile(file); err != nil {
			return ""
		}
	}
	strip := func(s string) string {
		if strings.HasPrefix(s, "# Written by dockarr") {
			_, s, _ = strings.Cut(s, "\n")
		}
		return s
	}
	a, b := strip(string(old)), strip(content)
	if a == b {
		return ""
	}
	name := filepath.Base(file)
	return udiff.Unified("applied/"+name, "pending/"+name, a, b)
}
