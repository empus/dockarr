package chat

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/irc"
	t "github.com/empus/dockarr/internal/irctext"
	"github.com/empus/dockarr/internal/notify"
)

const (
	alertMerge = 5 * time.Second // alerts this close together go out as one batch
	alertLines = 4               // most lines a batch sends; the rest are counted
)

// alertState batches alerts per channel and remembers open problems, to
// say how long they lasted.
type alertState struct {
	mu       sync.Mutex
	batches  map[string]*alertBatch // bot ID + channel
	problems map[string]time.Time   // topic + title → when it broke
}

type alertBatch struct {
	b       *bot
	channel string
	lines   []string
	problem bool
}

// categoryOf is the alert category a dockarr notification belongs to.
func categoryOf(m notify.Message) string {
	switch m.Kind {
	case notify.Repair:
		return CatRepairs
	case notify.Update:
		return CatUpdates
	}
	if slices.Contains(Categories, m.Topic) {
		return m.Topic
	}
	return CatApps
}

// alertEmoji is the prefix for a notification.
func alertEmoji(cat string, kind notify.Kind) string {
	switch {
	case kind == notify.Problem:
		return t.Problem
	case kind == notify.Fixed:
		return t.OK
	case kind == notify.Repair:
		return t.Repaired
	case kind == notify.Update:
		return t.Update
	}
	switch cat {
	case CatRequests:
		return t.Request
	case CatAvailable:
		return t.New
	case CatImports, CatDownloads:
		return t.Download
	case CatStorage:
		return t.Storage
	case CatVPN:
		return t.Shield
	}
	return t.Info
}

// alertLine is a notification as one IRC line.
func alertLine(cat string, m notify.Message, outcome string) string {
	title := t.Clean(m.Title, 60)
	if m.Kind == notify.Problem {
		title = t.C(t.Red, title)
	} else if m.Kind == notify.Fixed {
		title = t.C(t.Green, title)
	}
	line := alertEmoji(cat, m.Kind) + " " + t.B(title)
	if text := t.Clean(m.Text, 300); text != "" {
		line += t.Sep + text
	}
	if outcome != "" {
		line += " " + t.C(t.Grey, "("+outcome+")")
	}
	return line
}

// post sends a notification to every channel that takes its category.
func (m *Manager) post(cat string, msg notify.Message) {
	a := &m.alerts
	key := msg.Topic + "\x00" + strings.ToLower(msg.Title)
	outcome := ""
	a.mu.Lock()
	if a.problems == nil {
		a.problems = map[string]time.Time{}
	}
	switch msg.Kind {
	case notify.Problem:
		if _, open := a.problems[key]; !open {
			a.problems[key] = time.Now()
		}
	case notify.Fixed:
		if at, open := a.problems[key]; open {
			outcome = "recovered after " + t.Duration(time.Since(at))
			delete(a.problems, key)
		}
	}
	a.mu.Unlock()
	m.broadcast(cat, alertLine(cat, msg, outcome), msg.Kind == notify.Problem)
}

// broadcast sends a line to every channel that takes cat.
func (m *Manager) broadcast(cat, line string, problem bool) {
	m.mu.Lock()
	bots := make([]*bot, 0, len(m.bots))
	for _, b := range m.bots {
		bots = append(bots, b)
	}
	m.mu.Unlock()
	for _, b := range bots {
		b.mu.Lock()
		running := b.client != nil
		var chans []string
		for _, ch := range b.cfg.Channels {
			if slices.Contains(ch.Alerts, cat) {
				chans = append(chans, ch.Name)
			}
		}
		b.mu.Unlock()
		if !running {
			continue
		}
		for _, ch := range chans {
			m.queueAlert(b, ch, line, problem)
		}
	}
}

// queueAlert adds a line to the channel's batch, starting one that goes
// out after alertMerge.
func (m *Manager) queueAlert(b *bot, channel, line string, problem bool) {
	a := &m.alerts
	key := fmt.Sprintf("%d\x00%s", b.id, strings.ToLower(channel))
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.batches == nil {
		a.batches = map[string]*alertBatch{}
	}
	if bt := a.batches[key]; bt != nil {
		bt.lines = append(bt.lines, line)
		bt.problem = bt.problem || problem
		return
	}
	a.batches[key] = &alertBatch{b: b, channel: channel, lines: []string{line}, problem: problem}
	time.AfterFunc(alertMerge, func() { m.flush(key) })
}

// flush sends a channel's batch as NOTICEs that flood control drops first.
func (m *Manager) flush(key string) {
	a := &m.alerts
	a.mu.Lock()
	bt := a.batches[key]
	delete(a.batches, key)
	a.mu.Unlock()
	if bt == nil {
		return
	}
	b := bt.b
	b.mu.Lock()
	client := b.client
	cfg := b.cfg
	b.mu.Unlock()
	if client == nil || !slices.ContainsFunc(client.Joined(), func(c string) bool { return client.Same(c, bt.channel) }) {
		return
	}
	var chcfg *ChannelConfig
	for i := range cfg.Channels {
		if client.Same(cfg.Channels[i].Name, bt.channel) {
			chcfg = &cfg.Channels[i]
		}
	}
	lines := bt.lines
	if len(lines) > alertLines {
		more := len(lines) - (alertLines - 1)
		lines = append(lines[:alertLines-1:alertLines-1], t.C(t.Grey, fmt.Sprintf("… and %d more alerts (see dockarr)", more)))
	}
	if n := client.TakeDropped()[bt.channel]; n > 0 {
		lines = append(lines, t.C(t.Grey, fmt.Sprintf("(%s dropped earlier by flood control)", plural(n, "alert"))))
	}
	if bt.problem {
		var here []string
		for _, n := range cfg.Highlight {
			if _, in := client.Prefixes(bt.channel, n); in {
				here = append(here, n)
			}
		}
		if len(here) > 0 {
			lines[0] = strings.Join(here, ", ") + ": " + lines[0]
		}
	}
	st := chanStyle(client, chcfg, bt.channel)
	for _, l := range lines {
		client.Say(bt.channel, t.Render(l, st), irc.Alert, true)
	}
	b.mu.Lock()
	b.stats.Alerts += len(bt.lines)
	if b.stats.LastAlert == nil {
		b.stats.LastAlert = map[string]time.Time{}
	}
	b.stats.LastAlert[bt.channel] = time.Now()
	b.mu.Unlock()
}
