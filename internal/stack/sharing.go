package stack

import (
	"context"
	"io"
	"maps"
	"slices"
	"strings"
)

// withSharers adds to ids the deployed services that share the network of
// one of them (qBittorrent shares gluetun's). Docker ties such a service to
// one container of its network's owner, so whenever the owner is recreated
// or restarted the sharer must be recreated too, or it's left with no
// network (and Docker can't start it once the old owner is gone).
func withSharers(f File, ids []string) []string {
	out := slices.Clone(ids)
	for _, name := range slices.Sorted(maps.Keys(f.Services)) {
		owner, ok := strings.CutPrefix(f.Services[name].NetworkMode, "service:")
		if ok && slices.Contains(ids, owner) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// HasSharers reports whether other deployed services share id's network.
func (m *Manager) HasSharers(id string) bool {
	d, err := readDisk(m.paths.Dir)
	return err == nil && len(withSharers(d.file, []string{id})) > 1
}

// Recreate recreates a deployed service from its applied definition (pending
// changes aren't applied), with the services sharing its network. It starts
// a stopped service, and repairs one whose network's owner was replaced.
func (m *Manager) Recreate(ctx context.Context, w io.Writer, id string) error {
	d, err := readDisk(m.paths.Dir)
	if err != nil {
		return err
	}
	if _, ok := d.file.Services[id]; !ok {
		return &ValidationError{"service", id + " is not deployed by dockarr"}
	}
	if !m.busy.TryLock() {
		return ErrBusy
	}
	defer m.busy.Unlock()
	args := []string{"up", "--detach", "--no-deps", "--force-recreate"}
	return m.runner.Run(ctx, w, append(args, withSharers(d.file, []string{id})...)...)
}
