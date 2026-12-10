package chat

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
)

// sealName binds a sealed value to its bot and name.
func sealName(botID int64, name string) string { return fmt.Sprintf("chat.%d.%s", botID, name) }

// openSecrets unseals a bot's secrets.
func (m *Manager) openSecrets(botID int64, raw string) (map[string]string, error) {
	sealed := map[string]string{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &sealed); err != nil {
			return nil, fmt.Errorf("read bot secrets: %w", err)
		}
	}
	out := make(map[string]string, len(sealed))
	for k, v := range sealed {
		plain, err := m.d.Box.Unseal(sealName(botID, k), v)
		if err != nil {
			return nil, err
		}
		out[k] = plain
	}
	return out, nil
}

// sealSecrets seals a bot's secrets for the database.
func (m *Manager) sealSecrets(botID int64, plain map[string]string) string {
	sealed := make(map[string]string, len(plain))
	for k, v := range plain {
		sealed[k] = m.d.Box.Seal(sealName(botID, k), v)
	}
	b, _ := json.Marshal(sealed)
	return string(b)
}

// mergeSecrets applies changes from the API to a bot's secrets: a nil value
// keeps the secret, "" removes it, anything else replaces it. Secrets of
// servers and channels no longer in cfg are dropped.
func mergeSecrets(cfg BotConfig, old map[string]string, changes map[string]*string) (map[string]string, error) {
	valid := map[string]bool{SecretSASL: true, SecretServices: true, SecretClientKey: true, SecretSOCKS: true}
	for _, s := range cfg.Servers {
		valid[ServerSecret(s)] = true
	}
	for _, ch := range cfg.Channels {
		valid[ChannelSecret(ch.Name)] = true
	}
	out := maps.Clone(old)
	if out == nil {
		out = map[string]string{}
	}
	for k, v := range changes {
		if !valid[k] {
			return nil, fmt.Errorf("unknown secret %q", k)
		}
		switch {
		case v == nil:
		case *v == "":
			delete(out, k)
		case !singleLine(*v) && k != SecretClientKey:
			return nil, fmt.Errorf("%s must be one line", k)
		case strings.HasPrefix(k, "key:") && strings.ContainsAny(*v, " ,"):
			return nil, fmt.Errorf("a channel key can't contain spaces or commas")
		default:
			out[k] = *v
		}
	}
	for k := range out {
		if !valid[k] {
			delete(out, k)
		}
	}
	return out, nil
}

// secretsSet reports which secrets have a value, for the API.
func secretsSet(s map[string]string) map[string]bool {
	out := make(map[string]bool, len(s))
	for k := range s {
		out[k] = true
	}
	return out
}
