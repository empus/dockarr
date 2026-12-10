package stack

import (
	"cmp"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/catalog"
)

// Each service's container is named after its ID unless the user renamed it
// (catalog.ContainerNameKey), because another container already had that
// name. Docker commands that name a container use Container.

// ContainerNameOf is the container name a service is set to have.
func ContainerNameOf(mf *catalog.Manifest, cfg *Config) string {
	if sc := cfg.Services[mf.ID]; sc != nil {
		return cmp.Or(sc.Values[catalog.ContainerNameKey], mf.ID)
	}
	return mf.ID
}

// nameCache holds the applied compose file's container names, read again
// whenever the file changes.
type nameCache struct {
	mu    sync.Mutex
	mod   time.Time
	names map[string]string // service ID -> container name
}

// Container is the name of a service's container as applied: its
// container_name in compose.yaml, which is its ID unless it was renamed.
func (m *Manager) Container(id string) string {
	c := &m.names
	c.mu.Lock()
	defer c.mu.Unlock()
	if fi, err := os.Stat(filepath.Join(m.paths.Dir, "compose.yaml")); err == nil && !fi.ModTime().Equal(c.mod) {
		if d, err := readDisk(m.paths.Dir); err == nil {
			c.names, c.mod = map[string]string{}, fi.ModTime()
			for id, svc := range d.file.Services {
				c.names[id] = svc.ContainerName
			}
		}
	}
	return cmp.Or(c.names[id], id)
}
