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
	"sync"

	"github.com/aymanbagabas/go-udiff"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/store"
)

// ErrBusy means another stack operation is still running.
var ErrBusy = errors.New("another stack operation is running")

// IssuesError blocks an apply until the listed problems are fixed.
type IssuesError struct{ Issues []Issue }

func (e *IssuesError) Error() string {
	msgs := make([]string, len(e.Issues))
	for i, is := range e.Issues {
		msgs[i] = is.Service + ": " + is.Message
	}
	return "fix these first: " + strings.Join(msgs, "; ")
}

// Runner runs docker compose against the stack project.
type Runner interface {
	Run(ctx context.Context, w io.Writer, args ...string) error
}

// Manager owns the stack's desired state and applies it.
type Manager struct {
	store  store.Store
	box    *secrets.Box
	cat    *catalog.Catalog
	paths  Paths
	runner Runner
	busy   sync.Mutex
	// Preflight, when set, checks the host folders that the services about
	// to start mount (the settings named in uses: data_dir, scratch_dir), so
	// Docker never creates a missing one, empty, on the system disk.
	Preflight func(ctx context.Context, uses []string) error
}

// NewManager wires a Manager.
func NewManager(st store.Store, box *secrets.Box, cat *catalog.Catalog, p Paths, r Runner) *Manager {
	return &Manager{store: st, box: box, cat: cat, paths: p, runner: r}
}

// Catalog returns the service catalog.
func (m *Manager) Catalog() *catalog.Catalog { return m.cat }

// Change is a pending difference between the desired and applied stack.
type Change struct {
	Service string `json:"service"`
	Action  string `json:"action" enum:"add,update,remove"`
	Secrets bool   `json:"secrets" doc:"Secret values changed (their contents are never shown)"`
}

// Plan describes what an apply would do.
type Plan struct {
	Changes  []Change `json:"changes"`
	Issues   []Issue  `json:"issues"`
	Diff     string   `json:"diff" doc:"Unified diff of the compose file (secrets live in separate env files)"`
	Deployed []string `json:"deployed" doc:"Services in the applied compose file"`
}

// Plan compares the desired stack with the applied one.
func (m *Manager) Plan(ctx context.Context) (Plan, error) {
	_, r, d, err := m.load(ctx)
	if err != nil {
		return Plan{}, err
	}
	p := Plan{Changes: changes(r, d), Issues: r.Issues, Deployed: slices.Sorted(maps.Keys(d.file.Services))}
	if p.Issues == nil {
		p.Issues = []Issue{}
	}
	if len(p.Changes) > 0 {
		p.Diff = udiff.Unified("applied/compose.yaml", "pending/compose.yaml", string(d.raw), string(r.File.Marshal()))
	}
	return p, nil
}

func (m *Manager) load(ctx context.Context) (*Config, Rendered, disk, error) {
	cfg, err := m.Config(ctx)
	if err != nil {
		return nil, Rendered{}, disk{}, err
	}
	d, err := readDisk(m.paths.Dir)
	return cfg, Render(m.cat, cfg, m.paths), d, err
}

func changes(r Rendered, d disk) []Change {
	out := []Change{}
	ids := slices.Sorted(maps.Keys(r.File.Services))
	for id := range d.file.Services {
		if _, ok := r.File.Services[id]; !ok {
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		want, wanted := r.File.Services[id]
		have, had := d.file.Services[id]
		secretsChanged := !bytes.Equal(r.Secrets[id], d.secrets[id])
		switch {
		case !had:
			out = append(out, Change{id, "add", len(r.Secrets[id]) > 0})
		case !wanted:
			out = append(out, Change{id, "remove", false})
		case secretsChanged || !bytes.Equal(serviceYAML(want), serviceYAML(have)):
			out = append(out, Change{id, "update", secretsChanged})
		}
	}
	return out
}

// PrepareApply checks and reserves an apply of the given services' pending
// changes (all of them when ids is empty). Call the returned function exactly
// once, usually in a background task, to perform it.
func (m *Manager) PrepareApply(ctx context.Context, ids []string) (func(context.Context, io.Writer) error, error) {
	cfg, r, d, err := m.load(ctx)
	if err != nil {
		return nil, err
	}
	all := len(ids) == 0
	pending := map[string]Change{}
	for _, c := range changes(r, d) {
		pending[c.Service] = c
	}
	set := map[string]bool{}
	for _, id := range ids {
		if _, ok := m.cat.Get(id); !ok {
			return nil, &ValidationError{"services", "unknown service " + id}
		}
		if _, ok := pending[id]; !ok {
			return nil, &ValidationError{"services", id + " has no pending changes"}
		}
		set[id] = true
	}
	if all {
		for id := range pending {
			set[id] = true
		}
	}
	// A service can only start if what it depends on is deployed too.
	for id := range maps.Clone(set) {
		if mf, ok := m.cat.Get(id); ok && cfg.Services[id].Enabled {
			for _, dep := range RequiresOf(mf, cfg) {
				if _, deployed := d.file.Services[dep]; !deployed {
					set[dep] = true
				}
			}
		}
	}
	if len(set) == 0 {
		return nil, &ValidationError{"services", "nothing to apply"}
	}
	if issues := r.IssuesFor(set); len(issues) > 0 {
		return nil, &IssuesError{issues}
	}
	if !m.busy.TryLock() {
		return nil, ErrBusy
	}
	return func(ctx context.Context, w io.Writer) error {
		defer m.busy.Unlock()
		return m.apply(ctx, w, cfg, r, d, slices.Sorted(maps.Keys(set)), all)
	}, nil
}

func (m *Manager) apply(ctx context.Context, w io.Writer, cfg *Config, r Rendered, d disk, set []string, all bool) error {
	var up, remove []string
	for _, id := range set {
		if _, ok := r.File.Services[id]; ok {
			up = append(up, id)
		} else {
			remove = append(remove, id)
		}
	}
	if len(remove) > 0 {
		fmt.Fprintf(w, "Removing %v\n", remove)
		if err := m.runner.Run(ctx, w, append([]string{"rm", "--stop", "--force"}, remove...)...); err != nil {
			return err
		}
	}

	merged := File{Name: Project, Services: maps.Clone(d.file.Services)}
	for _, id := range set {
		if svc, ok := r.File.Services[id]; ok {
			merged.Services[id] = svc
		} else {
			delete(merged.Services, id)
		}
	}
	if !all {
		up = withSharers(merged, up)
	}
	if err := m.preflight(ctx, up); err != nil {
		return err
	}
	for _, id := range up {
		if err := m.ensureAppData(w, cfg, id, r.Files[id]); err != nil {
			return err
		}
		if p, ok := r.INI[id]; ok {
			if err := m.applyINI(ctx, w, cfg, d, id, p); err != nil {
				return err
			}
		}
	}
	restore, err := m.write(merged, r, d, set)
	if err != nil {
		return err
	}
	if len(up) == 0 {
		return nil
	}
	args := []string{"up", "--detach", "--pull", "missing"}
	if all {
		args = append(args, "--remove-orphans")
	} else {
		args = append(args, up...)
	}
	if err := m.runner.Run(ctx, w, args...); err != nil {
		fmt.Fprintln(w, "Apply failed; the previous compose file was restored so you can retry.")
		restore()
		return err
	}
	return nil
}

// write saves the compose file and the secret files of the services in set.
// restore puts the previous versions back.
func (m *Manager) write(f File, r Rendered, d disk, set []string) (restore func(), err error) {
	restore = func() {
		if d.exists {
			writeAtomic(filepath.Join(m.paths.Dir, "compose.yaml"), d.raw, 0o644)
		} else {
			os.Remove(filepath.Join(m.paths.Dir, "compose.yaml"))
		}
		for _, id := range set {
			if old, ok := d.secrets[id]; ok {
				writeAtomic(secretPath(m.paths.Dir, id), old, 0o600)
			} else {
				os.Remove(secretPath(m.paths.Dir, id))
			}
		}
	}
	for _, id := range set {
		if s, ok := r.Secrets[id]; ok {
			err = writeAtomic(secretPath(m.paths.Dir, id), s, 0o600)
		} else if rmErr := os.Remove(secretPath(m.paths.Dir, id)); !errors.Is(rmErr, os.ErrNotExist) {
			err = rmErr
		}
		if err != nil {
			restore()
			return nil, fmt.Errorf("write secrets for %s: %w", id, err)
		}
	}
	if err := writeAtomic(filepath.Join(m.paths.Dir, "compose.yaml"), f.Marshal(), 0o644); err != nil {
		restore()
		return nil, fmt.Errorf("write compose file: %w", err)
	}
	return restore, nil
}

// ensureAppData creates a service's app data folder owned by the container
// user (Docker would otherwise create it as root, which most images can't
// use) and writes the service's config files.
func (m *Manager) ensureAppData(w io.Writer, cfg *Config, id string, files map[string][]byte) error {
	mf, _ := m.cat.Get(id)
	if !slices.ContainsFunc(mf.Volumes, func(v catalog.Volume) bool { return v.Source == catalog.SourceAppData }) {
		return nil
	}
	dir := filepath.Join(m.paths.AppData, id)
	if _, err := os.Stat(dir); err != nil {
		err := os.MkdirAll(dir, 0o755)
		if err == nil {
			uid, _ := strconv.Atoi(cfg.Global["puid"])
			gid, _ := strconv.Atoi(cfg.Global["pgid"])
			err = os.Chown(dir, uid, gid)
		}
		if err != nil {
			fmt.Fprintf(w, "warning: prepare %s: %v\n", dir, err)
		}
	}
	for p, content := range files {
		if err := writeAtomic(filepath.Join(dir, filepath.FromSlash(p)), content, 0o644); err != nil {
			return fmt.Errorf("write %s config %s: %w", id, p, err)
		}
	}
	return nil
}

// PrepareUpdate reserves pulling a deployed service's image and recreating it
// if the image changed. Pending config changes for it are not applied.
func (m *Manager) PrepareUpdate(id string) (func(context.Context, io.Writer) error, error) {
	d, err := readDisk(m.paths.Dir)
	if err != nil {
		return nil, err
	}
	if _, ok := d.file.Services[id]; !ok {
		return nil, &ValidationError{"service", id + " is not deployed by dockarr"}
	}
	if !m.busy.TryLock() {
		return nil, ErrBusy
	}
	return func(ctx context.Context, w io.Writer) error {
		defer m.busy.Unlock()
		if err := m.preflight(ctx, []string{id}); err != nil {
			return err
		}
		if err := m.runner.Run(ctx, w, "pull", id); err != nil {
			return err
		}
		return m.runner.Run(ctx, w, append([]string{"up", "--detach"}, withSharers(d.file, []string{id})...)...)
	}, nil
}

// preflight runs Preflight for the host folders the services in ids mount.
func (m *Manager) preflight(ctx context.Context, ids []string) error {
	if m.Preflight == nil {
		return nil
	}
	uses := map[string]bool{}
	for _, id := range ids {
		mf, _ := m.cat.Get(id)
		for _, v := range mf.Volumes {
			switch v.Source {
			case catalog.SourceData:
				uses["data_dir"] = true
			case catalog.SourceScratch:
				uses["scratch_dir"] = true
			}
		}
	}
	if len(uses) == 0 {
		return nil
	}
	return m.Preflight(ctx, slices.Sorted(maps.Keys(uses)))
}

// Desired renders the stack as it would be applied now, ignoring issues.
func (m *Manager) Desired(ctx context.Context) (File, error) {
	cfg, err := m.Config(ctx)
	if err != nil {
		return File{}, err
	}
	return Render(m.cat, cfg, m.paths).File, nil
}

// Paths returns where the stack and app data live.
func (m *Manager) Paths() Paths { return m.paths }
