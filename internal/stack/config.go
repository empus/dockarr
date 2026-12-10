// Package stack turns the catalog plus the user's settings into the media
// stack's compose project ("dockarr-stack"), shows what would change, and
// applies it with docker compose. The stack is deliberately a separate
// compose project from dockarr itself; see docs/architecture.md.
package stack

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/version"
)

// Project is the compose project name of the media stack.
const Project = "dockarr-stack"

// Config is the desired state: global values and each service's settings,
// with defaults applied and secrets in plain text.
type Config struct {
	Global   map[string]string
	Services map[string]*ServiceConfig
	// SaltKey keys the salts of password hashes dockarr renders (pbkdf2), so
	// they stay the same between renders without revealing the password.
	SaltKey []byte
}

// ServiceConfig is one service's desired state.
type ServiceConfig struct {
	Enabled bool
	Values  map[string]string
	Stored  map[string]bool // keys with a saved (non-default) value
	// Tag is the image tag an update moved it to; empty for the catalog's.
	// It's used only while it's newer than the catalog's (see ImageOf).
	Tag string
}

// ValidationError is a bad setting value from the user.
type ValidationError struct{ Field, Message string }

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

// Setting keys in the store.
func globalKey(k string) string      { return "global." + k }
func serviceKey(id, k string) string { return "service." + id + "." + k }
func tagKey(id string) string        { return "image." + id }

const enabledKey = "enabled"

// Config loads the desired state, unsealing secrets.
func (m *Manager) Config(ctx context.Context) (*Config, error) {
	rows, err := m.store.Settings(ctx)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	stored := make(map[string]string, len(rows))
	for _, r := range rows {
		v := r.Value
		if r.Secret {
			if v, err = m.box.Unseal(r.Key, r.Value); err != nil {
				return nil, err
			}
		}
		stored[r.Key] = v
	}

	if err := m.generate(ctx, stored); err != nil {
		return nil, err
	}
	cfg := &Config{Global: map[string]string{}, Services: map[string]*ServiceConfig{}, SaltKey: m.box.Derive("password-salt")}
	for _, s := range m.cat.Global {
		cfg.Global[s.Key] = valueOr(stored, globalKey(s.Key), s.Default)
	}
	for _, mf := range m.cat.Services {
		sc := &ServiceConfig{Values: map[string]string{}, Stored: map[string]bool{}}
		sc.Enabled = valueOr(stored, serviceKey(mf.ID, enabledKey), fmt.Sprint(mf.Default)) == "true"
		for _, s := range mf.Settings {
			k := serviceKey(mf.ID, s.Key)
			_, sc.Stored[s.Key] = stored[k]
			sc.Values[s.Key] = valueOr(stored, k, s.Default)
		}
		sc.Tag = stored[tagKey(mf.ID)]
		cfg.Services[mf.ID] = sc
	}
	return cfg, nil
}

// UpdateGlobal saves global values. An empty value resets to the default.
func (m *Manager) UpdateGlobal(ctx context.Context, values map[string]string) error {
	var put []store.Setting
	var del []string
	for k, v := range values {
		s, ok := m.cat.GlobalSetting(k)
		if !ok {
			return &ValidationError{k, "unknown setting"}
		}
		if err := m.stage(globalKey(k), s, v, &put, &del); err != nil {
			return err
		}
	}
	return m.store.SaveSettings(ctx, put, del)
}

// UpdateService saves a service's enabled flag and values. An empty value
// resets to the default (for secrets: clears it).
func (m *Manager) UpdateService(ctx context.Context, id string, enabled *bool, values map[string]string) error {
	mf, ok := m.cat.Get(id)
	if !ok {
		return &ValidationError{"service", "unknown service " + id}
	}
	var put []store.Setting
	var del []string
	if enabled != nil {
		put = append(put, store.Setting{Key: serviceKey(id, enabledKey), Value: fmt.Sprint(*enabled)})
	}
	for k, v := range values {
		s, ok := mf.Setting(k)
		if !ok {
			return &ValidationError{k, "unknown setting"}
		}
		if err := m.stage(serviceKey(id, k), s, v, &put, &del); err != nil {
			return err
		}
	}
	return m.store.SaveSettings(ctx, put, del)
}

func (m *Manager) stage(key string, s catalog.Setting, v string, put *[]store.Setting, del *[]string) error {
	val := strings.TrimSpace(v)
	if val == "" {
		*del = append(*del, key)
		return nil
	}
	if err := catalog.Validate(s, val); err != nil {
		return &ValidationError{s.Key, err.Error()}
	}
	if s.Type == catalog.TypeSecret {
		*put = append(*put, store.Setting{Key: key, Value: m.box.Seal(key, val), Secret: true})
	} else {
		*put = append(*put, store.Setting{Key: key, Value: val})
	}
	return nil
}

// generate creates and saves random values for "generate" secrets that have
// none yet, such as API keys only the containers use.
func (m *Manager) generate(ctx context.Context, stored map[string]string) error {
	var put []store.Setting
	for _, mf := range m.cat.Services {
		for _, s := range mf.Settings {
			k := serviceKey(mf.ID, s.Key)
			if _, ok := stored[k]; s.Generate && !ok {
				v := randomToken()
				stored[k] = v
				put = append(put, store.Setting{Key: k, Value: m.box.Seal(k, v), Secret: true})
			}
		}
	}
	if len(put) == 0 {
		return nil
	}
	return m.store.SaveSettings(ctx, put, nil)
}

// randomToken is 32 hex characters (128 bits).
func randomToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func valueOr(m map[string]string, k, def string) string {
	if v, ok := m[k]; ok {
		return v
	}
	return def
}

// tagPattern is what a Docker image tag may be.
var tagPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

// SetTag moves a service to another tag of its image (an update or a
// rollback); empty goes back to the catalog's. It takes effect when the
// service is applied.
func (m *Manager) SetTag(ctx context.Context, id, tag string) error {
	if _, ok := m.cat.Get(id); !ok {
		return &ValidationError{"service", "unknown service " + id}
	}
	if tag == "" {
		return m.store.SaveSettings(ctx, nil, []string{tagKey(id)})
	}
	if !tagPattern.MatchString(tag) {
		return &ValidationError{"tag", "not an image tag: " + tag}
	}
	return m.store.SaveSettings(ctx, []store.Setting{{Key: tagKey(id), Value: tag}}, nil)
}

// TagOf is the tag a service runs: the one an update moved it to while
// that's newer than the catalog's for this architecture, else the catalog's.
func TagOf(mf *catalog.Manifest, sc *ServiceConfig, arch string) string {
	tag := mf.TagFor(arch)
	if sc != nil && sc.Tag != "" && version.Newer(sc.Tag, tag) {
		return sc.Tag
	}
	return tag
}
