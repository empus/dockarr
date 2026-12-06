package stack

import (
	"context"
	"path/filepath"
)

// Record writes the current rendering of some env vars of a deployed service
// into the applied compose file, without recreating it. It's for a change
// the service already made live (gluetun moved to another VPN server through
// its control server), so the next recreate keeps it and the plan doesn't
// show it as pending. Other pending changes of the service stay pending.
func (m *Manager) Record(ctx context.Context, id string, keys ...string) error {
	_, r, d, err := m.load(ctx)
	if err != nil {
		return err
	}
	have, ok := d.file.Services[id]
	want, wanted := r.File.Services[id]
	if !ok || !wanted {
		return nil // not deployed, or being removed: nothing to record
	}
	if !m.busy.TryLock() {
		return ErrBusy
	}
	defer m.busy.Unlock()
	env := map[string]string{}
	for k, v := range have.Environment {
		env[k] = v
	}
	for _, k := range keys {
		if v, ok := want.Environment[k]; ok {
			env[k] = v
		} else {
			delete(env, k)
		}
	}
	have.Environment = env
	d.file.Services[id] = have
	return writeAtomic(filepath.Join(m.paths.Dir, "compose.yaml"), d.file.Marshal(), 0o644)
}
