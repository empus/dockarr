package chat

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/irc"
	t "github.com/empus/dockarr/internal/irctext"
	"github.com/empus/dockarr/internal/requests"
)

// watchEvery is how often the bots look for new requests and imports.
const watchEvery = time.Minute

// watcher remembers what the bots have already announced.
type watcher struct {
	mu      sync.Mutex
	primed  bool
	state   map[int]string       // request ID → its last state
	imports map[string]time.Time // import key → when seen
	askedBy map[int]asker        // request ID → who asked on IRC
}

// asker is who made a request from IRC, to tell them when it's ready.
type asker struct {
	bot  int64
	nick string
	at   time.Time
}

// requested remembers who asked for a request from IRC. Users with an
// account are found by it; the nick is for users matched by host.
func (m *Manager) requested(id int, bot int64, _ []string, nick string) {
	if id == 0 {
		return
	}
	w := &m.news
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.askedBy == nil {
		w.askedBy = map[int]asker{}
	}
	w.askedBy[id] = asker{bot, nick, time.Now()}
}

// watch polls Seerr and the imports while bots run, announcing new
// requests, finished ones (and telling whoever asked) and imports.
func (m *Manager) watch(ctx context.Context) {
	tick := time.NewTicker(watchEvery)
	defer tick.Stop()
	for {
		if m.anyRunning() {
			m.pollRequests(ctx)
			m.pollImports(ctx)
			m.news.mu.Lock()
			m.news.primed = true
			m.news.mu.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (m *Manager) anyRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range m.bots {
		b.mu.Lock()
		on := b.client != nil
		b.mu.Unlock()
		if on {
			return true
		}
	}
	return false
}

func requestKey(r requests.Request) string {
	switch {
	case r.Media == "available":
		return "available"
	case r.Status == "declined":
		return "declined"
	}
	return r.Status
}

func (m *Manager) pollRequests(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	list, err := m.d.Seerr.Find(ctx, requests.Query{Modified: true, Take: 30})
	if err != nil {
		slog.Debug("chat: read requests", "err", err)
		return
	}
	w := &m.news
	w.mu.Lock()
	if w.state == nil {
		w.state = map[int]string{}
	}
	primed := w.primed
	type change struct {
		r    requests.Request
		was  string
		by   asker
		seen bool
	}
	var changes []change
	for _, r := range list {
		now := requestKey(r)
		was, seen := w.state[r.ID]
		w.state[r.ID] = now
		if primed && was != now {
			changes = append(changes, change{r, was, w.askedBy[r.ID], seen})
		}
	}
	for id, a := range w.askedBy {
		if time.Since(a.at) > 60*24*time.Hour {
			delete(w.askedBy, id)
		}
	}
	w.mu.Unlock()
	for _, c := range changes {
		r := c.r
		name := requestName(r)
		switch requestKey(r) {
		case "pending":
			if !c.seen {
				m.broadcast(CatRequests, t.Request+" New request: "+t.B(name)+" by "+t.Clean(r.RequestedBy, 30)+t.Sep+t.C(t.Grey, "approve "+strconv.Itoa(r.ID)), false)
			}
		case "available":
			m.broadcast(CatAvailable, t.New+" "+t.B(name)+" is ready to watch"+t.C(t.Grey, " (asked for by "+t.Clean(r.RequestedBy, 30)+")"), false)
			m.tellAsker(r, c.by, t.New+" "+t.B(name)+", which you asked for, is ready to watch.")
		case "declined":
			m.tellAsker(r, c.by, t.Info+" Your request for "+t.B(name)+" was declined.")
		}
	}
}

func requestName(r requests.Request) string {
	name := kindEmoji(r.Type) + " " + titleYear(r.Title, r.Year)
	if len(r.Seasons) > 0 {
		name += " " + seasonsPhrase(r.Seasons)
	}
	return name
}

// tellAsker sends a private message to whoever asked for r, on every bot
// where they're online: users linked to the Seerr user who asked, found
// by account, and the nick that asked from IRC.
func (m *Manager) tellAsker(r requests.Request, by asker, text string) {
	m.mu.Lock()
	bots := make([]*bot, 0, len(m.bots))
	for _, b := range m.bots {
		bots = append(bots, b)
	}
	m.mu.Unlock()
	for _, b := range bots {
		b.mu.Lock()
		client, users := b.client, b.users
		b.mu.Unlock()
		if client == nil {
			continue
		}
		told := map[string]bool{}
		for _, u := range users {
			if u.SeerrID == 0 || u.SeerrID != r.RequestedByID {
				continue
			}
			for _, acct := range u.Accounts {
				if nick, ok := client.NickOfAccount(acct); ok && !told[strings.ToLower(nick)] {
					told[strings.ToLower(nick)] = true
					client.Say(nick, text, irc.Alert, false)
				}
			}
		}
		if by.bot == b.id && by.nick != "" && !told[strings.ToLower(by.nick)] && client.Online(by.nick) {
			client.Say(by.nick, text, irc.Alert, false)
		}
	}
}

// pollImports announces new imports, grouped per show.
func (m *Manager) pollImports(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	list, err := m.d.Downloads.Recent(ctx, 40)
	if err != nil {
		slog.Debug("chat: read imports", "err", err)
		return
	}
	w := &m.news
	w.mu.Lock()
	if w.imports == nil {
		w.imports = map[string]time.Time{}
	}
	primed := w.primed
	type group struct {
		title   string
		details []string
		failed  bool
	}
	var order []string
	groups := map[string]*group{}
	for _, f := range list {
		key := f.App + "\x00" + strconv.Itoa(f.ItemID) + "\x00" + strconv.Itoa(f.EpisodeID) + "\x00" + f.Date + "\x00" + f.Kind
		if _, seen := w.imports[key]; seen {
			continue
		}
		w.imports[key] = time.Now()
		if !primed {
			continue
		}
		gk := f.App + "\x00" + strconv.Itoa(f.ItemID) + "\x00" + f.Kind
		g := groups[gk]
		if g == nil {
			g = &group{title: f.Title, failed: f.Kind == "failed"}
			groups[gk] = g
			order = append(order, gk)
		}
		if f.Detail != "" {
			g.details = append(g.details, f.Detail)
		}
	}
	for k, at := range w.imports {
		if time.Since(at) > 7*24*time.Hour {
			delete(w.imports, k)
		}
	}
	w.mu.Unlock()
	for _, k := range order {
		g := groups[k]
		line := t.Download + " Imported " + t.B(t.Clean(g.title, 60))
		if g.failed {
			line = t.Problem + " Import failed: " + t.B(t.Clean(g.title, 60))
		}
		if len(g.details) > 0 {
			d := g.details
			extra := ""
			if len(d) > 6 {
				extra, d = " +"+strconv.Itoa(len(d)-6)+" more", d[:6]
			}
			line += " " + t.Clean(strings.Join(d, ", "), 120) + extra
		}
		m.broadcast(CatImports, line, g.failed)
	}
}
