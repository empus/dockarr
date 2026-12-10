package chat

import (
	"context"
	"slices"
	"time"

	"github.com/empus/dockarr/internal/irc"
)

// BotStatus is a bot's live state, for the status page.
type BotStatus struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Enabled    bool       `json:"enabled"`
	Connection irc.Status `json:"connection"`
	Stats      botStats   `json:"stats"`
	Notes      []string   `json:"notes" doc:"What the server's missing features mean for the bot"`
}

// capNotes explains the missing capabilities that change what the bot can do.
var capNotes = []struct {
	caps []string // all missing → the note applies
	note string
}{
	{[]string{"account-notify", "account-tag", "extended-join"}, "The server doesn't share login accounts, so users are only recognised by their host and can't be admins or owners."},
	{[]string{"account-tag"}, "Users are recognised from tracked logins rather than on each message; after a netsplit it takes a moment to catch up."},
	{[]string{"multi-prefix"}, "The bot sees only each user's highest channel status, which may hide a voice under an op."},
	{[]string{"message-tags"}, "The bot can't see which other users are bots, so it may answer them."},
}

// notes explains the effect of the capabilities a connected bot lacks.
func notes(st irc.Status) []string {
	out := []string{}
	if st.State != irc.Connected {
		return out
	}
	for _, n := range capNotes {
		all := true
		for _, cp := range n.caps {
			all = all && slices.Contains(st.MissingCaps, cp)
		}
		if all {
			out = append(out, n.note)
			if len(n.caps) > 1 {
				break // the broader note covers the narrower ones about accounts
			}
		}
	}
	if st.SASLError != "" {
		out = append(out, "Logging in failed: "+st.SASLError)
	}
	return out
}

func (b *bot) status() BotStatus {
	b.mu.Lock()
	s := BotStatus{ID: b.id, Name: b.name, Enabled: b.enabled, Stats: b.stats}
	s.Stats.LastAlert = make(map[string]time.Time, len(b.stats.LastAlert))
	for k, v := range b.stats.LastAlert {
		s.Stats.LastAlert[k] = v
	}
	client := b.client
	b.mu.Unlock()
	if client != nil {
		s.Connection = client.Status()
	} else {
		s.Connection = irc.Status{State: irc.Stopped, Caps: []string{}, MissingCaps: []string{}, Channels: []irc.ChannelStatus{}}
	}
	s.Notes = notes(s.Connection)
	return s
}

// Statuses is every bot's live state, by name.
func (m *Manager) Statuses() []BotStatus {
	m.mu.Lock()
	bots := make([]*bot, 0, len(m.bots))
	for _, b := range m.bots {
		bots = append(bots, b)
	}
	m.mu.Unlock()
	out := make([]BotStatus, len(bots))
	for i, b := range bots {
		out[i] = b.status()
	}
	sortBy(out, func(s BotStatus) string { return s.Name })
	return out
}

// Subscribe returns a channel of every bot's state every couple of
// seconds, until ctx ends.
func (m *Manager) Subscribe(ctx context.Context) <-chan []BotStatus {
	ch := make(chan []BotStatus, 1)
	m.mu.Lock()
	m.subs[ch] = struct{}{}
	m.mu.Unlock()
	go func() {
		<-ctx.Done()
		m.mu.Lock()
		delete(m.subs, ch)
		m.mu.Unlock()
	}()
	ch <- m.Statuses()
	return ch
}

// publish sends the bots' state to subscribers, dropping a reading a slow
// one hasn't taken yet.
func (m *Manager) publish(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		m.mu.Lock()
		n := len(m.subs)
		m.mu.Unlock()
		if n == 0 {
			continue
		}
		st := m.Statuses()
		m.mu.Lock()
		for ch := range m.subs {
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- st:
			default:
			}
		}
		m.mu.Unlock()
	}
}
