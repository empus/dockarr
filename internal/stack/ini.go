package stack

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// patchINI sets keys in one top-level section of an INI file, as SABnzbd
// writes it, and keeps every other line as it is. An Add value lists items to
// add to a comma-separated value; an empty Set value leaves its key alone.
func patchINI(raw []byte, p INIPatch) []byte {
	lines := strings.Split(string(raw), "\n")
	head := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "["+p.Section+"]" })
	if head < 0 {
		if len(raw) > 0 && !bytes.HasSuffix(raw, []byte("\n")) {
			lines = append(lines, "")
		}
		lines = append(lines[:len(lines)-1], "["+p.Section+"]", "")
		head = len(lines) - 2
	}
	end := len(lines)
	for i := head + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
			end = i
			break
		}
	}
	keys := append(slices.Collect(maps.Keys(p.Set)), slices.Collect(maps.Keys(p.Add))...)
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		at := slices.IndexFunc(lines[head+1:end], func(l string) bool {
			key, _, ok := strings.Cut(l, "=")
			return ok && strings.TrimSpace(key) == k
		})
		have := ""
		if at >= 0 {
			at += head + 1
			_, have, _ = strings.Cut(lines[at], "=")
			have = strings.TrimSpace(have)
		}
		want := p.Set[k]
		if add, ok := p.Add[k]; ok {
			want = addItems(have, add)
		}
		switch {
		case want == "" || want == have:
		case at >= 0:
			lines[at] = k + " = " + want
		default:
			lines = slices.Insert(lines, head+1, k+" = "+want)
			end++
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

// addItems adds the comma-separated items in add to list, unless it has them.
func addItems(list, add string) string {
	var items []string
	for _, s := range strings.Split(list, ",") {
		if s = strings.TrimSpace(s); s != "" {
			items = append(items, s)
		}
	}
	changed := false
	for _, s := range strings.Split(add, ",") {
		s = strings.TrimSpace(s)
		if s != "" && !slices.ContainsFunc(items, func(i string) bool { return strings.EqualFold(i, s) }) {
			items, changed = append(items, s), true
		}
	}
	if !changed {
		return list
	}
	return strings.Join(items, ", ")
}

// applyINI patches a service's own config file before it starts. The app
// rewrites the file while it runs, so a deployed one is stopped first; the
// apply then starts it again. A file that exists keeps its owner and mode.
func (m *Manager) applyINI(ctx context.Context, w io.Writer, cfg *Config, d disk, id string, p INIPatch) error {
	path := filepath.Join(m.paths.AppData, id, filepath.FromSlash(p.File))
	raw, err := os.ReadFile(path)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read %s's %s: %w", id, p.File, err)
	}
	out := patchINI(raw, p)
	if bytes.Equal(raw, out) {
		return nil
	}
	if _, deployed := d.file.Services[id]; deployed && exists {
		fmt.Fprintf(w, "Stopping %s to update its %s\n", id, p.File)
		if err := m.runner.Run(ctx, w, "stop", id); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "Updating %s's %s\n", id, p.File)
	if exists {
		// Rewritten in place, so it keeps its owner and mode.
		if err := os.WriteFile(path, out, 0); err != nil {
			return fmt.Errorf("write %s's %s: %w", id, p.File, err)
		}
		return nil
	}
	if err := writeAtomic(path, out, 0o644); err != nil {
		return fmt.Errorf("write %s's %s: %w", id, p.File, err)
	}
	uid, _ := strconv.Atoi(cfg.Global["puid"])
	gid, _ := strconv.Atoi(cfg.Global["pgid"])
	if err := os.Chown(path, uid, gid); err != nil {
		fmt.Fprintf(w, "warning: prepare %s: %v\n", path, err)
	}
	return nil
}
