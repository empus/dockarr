package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/irc"
)

// bot is one running (or stopped) bot.
type bot struct {
	m  *Manager
	id int64

	mu      sync.Mutex
	name    string
	enabled bool
	cfg     BotConfig
	secrets map[string]string
	users   []BotUser
	client  *irc.Client
	cancel  context.CancelFunc
	done    chan struct{}
	route   string // the connection route the client was built with

	pages     map[string]*page         // target + nick → the rest of a long reply
	pending   map[string]*confirm      // folded nick → an action waiting for "yes"
	searches  map[string]searchResults // folded nick → their last search
	limits    map[string]*limiter      // folded nick → their command rate
	global    limiter
	stats     botStats
	failing   int            // connection attempts in a row that failed
	joinFails map[string]int // channel → failed joins in a row
	told      bool           // a problem with this bot was sent to Discord and Pushover
}

// botStats are counters for the status page.
type botStats struct {
	Commands  int                  `json:"commands"`
	Alerts    int                  `json:"alerts"`
	LastAlert map[string]time.Time `json:"lastAlert" doc:"Channel → when it last got an alert"`
}

// BotUser is one of a bot's users.
type BotUser struct {
	ID     int64  `json:"id"`
	Handle string `json:"handle"`
	UserData
}

func newBot(m *Manager, id int64, name string, enabled bool, cfg BotConfig, sec map[string]string) *bot {
	return &bot{m: m, id: id, name: name, enabled: enabled, cfg: cfg, secrets: sec,
		pages: map[string]*page{}, pending: map[string]*confirm{}, limits: map[string]*limiter{}, joinFails: map[string]int{},
		global: limiter{rate: 20.0 / 60, burst: 20}, stats: botStats{LastAlert: map[string]time.Time{}}}
}

func (b *bot) view() BotView {
	b.mu.Lock()
	defer b.mu.Unlock()
	return BotView{ID: b.id, Name: b.name, Enabled: b.enabled, Config: b.cfg, Secrets: secretsSet(b.secrets)}
}

// irc is the bot's client, or nil while it's off.
func (b *bot) irc() *irc.Client {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.client
}

func (b *bot) loadUsers(ctx context.Context) error {
	rows, err := b.m.d.Store.ChatUsers(ctx, b.id)
	if err != nil {
		return fmt.Errorf("load users: %w", err)
	}
	users := make([]BotUser, 0, len(rows))
	for _, r := range rows {
		u := BotUser{ID: r.ID, Handle: r.Handle}
		if err := json.Unmarshal([]byte(r.Data), &u.UserData); err != nil {
			slog.Warn("chat: unreadable user", "bot", b.name, "user", r.Handle, "err", err)
			continue
		}
		users = append(users, u)
	}
	b.mu.Lock()
	b.users = users
	b.mu.Unlock()
	return nil
}

// start connects the bot.
func (b *bot) start(ctx context.Context) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.client != nil {
		return
	}
	cfg, err := b.ircConfig(ctx)
	if err != nil {
		slog.Warn("chat: bot can't start", "bot", b.name, "err", err)
		b.failing++
		return
	}
	b.route = cfg.Route
	b.client = irc.New(cfg, irc.Handler{Message: b.onMessage, Event: b.onEvent})
	cctx, cancel := context.WithCancel(ctx)
	b.cancel, b.done = cancel, make(chan struct{})
	go func(c *irc.Client, done chan struct{}) {
		defer close(done)
		c.Run(cctx)
	}(b.client, b.done)
}

// stop quits and waits (briefly) for the connection to close.
func (b *bot) stop() {
	b.mu.Lock()
	cancel, done := b.cancel, b.done
	b.client, b.cancel, b.done = nil, nil, nil
	b.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(6 * time.Second):
	}
}

// apply puts new settings into effect and says how.
func (b *bot) apply(ctx context.Context, name string, enabled bool, cfg BotConfig, sec map[string]string) string {
	b.mu.Lock()
	old, oldSec, wasOn, client := b.cfg, b.secrets, b.enabled, b.client
	b.name, b.enabled, b.cfg, b.secrets = name, enabled, cfg, sec
	b.mu.Unlock()
	switch {
	case !enabled && wasOn:
		b.stop()
		return Stopped
	case !enabled:
		return Applied
	case client == nil:
		if ctx != nil {
			b.start(ctx)
		}
		return Started
	}
	icfg, err := b.ircConfig(ctx)
	if err != nil {
		slog.Warn("chat: bot settings not applied", "bot", name, "err", err)
		return Applied
	}
	b.mu.Lock()
	routeChanged := icfg.Route != b.route
	b.route = icfg.Route
	b.mu.Unlock()
	reconnect := routeChanged || needsReconnect(old, cfg, oldSec, sec, client.Status().Server)
	client.Update(icfg, reconnect)
	if reconnect {
		return Reconnecting
	}
	return Applied
}

// needsReconnect reports whether a change needs a new connection: the
// server it's on was removed, or how it connects or logs in changed.
func needsReconnect(old, cfg BotConfig, oldSec, sec map[string]string, current string) bool {
	if old.Ident != cfg.Ident || old.Realname != cfg.Realname || old.Fingerprint != cfg.Fingerprint ||
		old.ClientCert != cfg.ClientCert || old.SASL != cfg.SASL || old.SASLUser != cfg.SASLUser ||
		old.ConnectVia != cfg.ConnectVia || old.SOCKSAddr != cfg.SOCKSAddr || old.SOCKSUser != cfg.SOCKSUser {
		return true
	}
	for _, k := range []string{SecretSASL, SecretClientKey, SecretSOCKS} {
		if oldSec[k] != sec[k] {
			return true
		}
	}
	if current == "" {
		return false
	}
	for _, s := range cfg.Servers {
		if strings.EqualFold(fmt.Sprintf("%s:%d", s.Host, s.Port), current) {
			return oldSec[ServerSecret(s)] != sec[ServerSecret(s)] || !slices.ContainsFunc(old.Servers, func(o ServerConfig) bool { return o == s })
		}
	}
	return true // the server it's on was removed
}

// ircConfig turns the bot's settings into the client's. Call with mu held.
func (b *bot) ircConfig(ctx context.Context) (irc.Config, error) {
	c, sec := b.cfg, b.secrets
	fill := strings.NewReplacer("{password}", sec[SecretServices], "{nick}", c.Nick, "{user}", c.ServicesUser)
	out := irc.Config{Nick: c.Nick, AltNick: c.AltNick, Ident: c.Ident, Realname: c.Realname,
		TLS:   irc.TLSOptions{Fingerprint: c.Fingerprint, CertPEM: c.ClientCert, KeyPEM: sec[SecretClientKey]},
		Flood: irc.Flood{Burst: float64(c.FloodBurst), Every: time.Duration(c.FloodEvery * float64(time.Second))},
		Quit:  c.Quit, Version: c.CTCPVersion, Route: c.ConnectVia, Secrets: slices.Collect(maps.Values(sec))}
	for _, s := range c.Servers {
		out.Servers = append(out.Servers, irc.Server{Host: s.Host, Port: s.Port, TLS: s.TLS, Password: sec[ServerSecret(s)]})
	}
	switch c.SASL {
	case "plain":
		out.SASL = irc.SASL{Mech: "PLAIN", User: c.SASLUser, Password: sec[SecretSASL]}
	case "external":
		out.SASL = irc.SASL{Mech: "EXTERNAL"}
	}
	svc := servicesFor(c)
	if svc.Login != "" && sec[SecretServices] != "" && (c.SASL == "none" || svc.Services != "nickserv") {
		out.OnConnect = append(out.OnConnect, fill.Replace(svc.Login))
	}
	for _, l := range c.OnConnect {
		out.OnConnect = append(out.OnConnect, fill.Replace(l))
	}
	if svc.Regain != "" && (sec[SecretServices] != "" || c.SASL != "none") {
		out.RegainCmd = fill.Replace(svc.Regain)
	}
	for _, ch := range c.Channels {
		out.Channels = append(out.Channels, irc.Channel{Name: ch.Name, Key: sec[ChannelSecret(ch.Name)],
			InviteCmd: fill.Replace(ch.InviteCmd), UnbanCmd: fill.Replace(ch.UnbanCmd)})
	}
	switch c.ConnectVia {
	case "gluetun":
		if ctx == nil {
			return out, fmt.Errorf("not running")
		}
		addr, user, pass, err := b.m.d.System.GluetunProxy(ctx)
		if err != nil {
			return out, err
		}
		out.Dial = irc.HTTPProxy(addr, user, pass, 300*time.Millisecond)
		out.Secrets = append(out.Secrets, pass)
	case "socks5":
		out.Dial = irc.SOCKS5Proxy(c.SOCKSAddr, c.SOCKSUser, sec[SecretSOCKS])
	}
	if b.m.dial != nil {
		out.Dial = b.m.dial
	}
	return out, nil
}

// onEvent reacts to the connection: auto-op and auto-voice, and the bot's
// own problems.
func (b *bot) onEvent(e irc.Event) {
	switch e.Kind {
	case irc.EvConnected:
		b.mu.Lock()
		b.failing = 0
		told := b.told
		b.told = false
		name := b.name
		b.mu.Unlock()
		if told {
			b.m.ownProblem(name, "Connected again.", true)
		}
	case irc.EvDisconnected:
		b.mu.Lock()
		b.failing++
		n, told, name := b.failing, b.told, b.name
		if n >= 3 && !told {
			b.told = true
		}
		b.mu.Unlock()
		if n >= 3 && !told && e.Err != nil {
			b.m.ownProblem(name, "Can't stay connected to IRC: "+e.Err.Error(), false)
		}
	case irc.EvBanned:
		b.mu.Lock()
		told, name := b.told, b.name
		b.told = true
		b.mu.Unlock()
		if !told {
			b.m.ownProblem(name, "The IRC server banned the bot: "+e.Text, false)
		}
	case irc.EvJoinFailed:
		b.mu.Lock()
		name := b.name
		b.mu.Unlock()
		b.joinTrouble(name, e.Channel, e.Text)
	case irc.EvJoined:
		b.mu.Lock()
		over := b.joinFails[strings.ToLower(e.Channel)] >= 3
		delete(b.joinFails, strings.ToLower(e.Channel))
		name := b.name
		b.mu.Unlock()
		if over {
			b.m.ownProblem(name, "Joined "+e.Channel+" again.", true)
		}
	case irc.EvUserJoined, irc.EvAccount:
		go b.autoModes(e)
	}
}

// joinTrouble reports a channel the bot failed to join three times in a
// row (about four minutes of retrying), once until it gets in.
func (b *bot) joinTrouble(name, channel, why string) {
	b.mu.Lock()
	key := strings.ToLower(channel)
	b.joinFails[key]++
	report := b.joinFails[key] == 3
	b.mu.Unlock()
	if report {
		b.m.ownProblem(name, fmt.Sprintf("Can't join %s: %s", channel, why), false)
	}
}
