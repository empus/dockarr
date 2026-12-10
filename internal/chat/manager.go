package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/irc"
	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/requests"
	"github.com/empus/dockarr/internal/store"
)

// Manager runs every bot.
type Manager struct {
	d Deps

	mu   sync.Mutex
	ctx  context.Context // Run's, for starting bots
	bots map[int64]*bot
	subs map[chan []BotStatus]struct{}

	dlMu   sync.Mutex
	dl     snapshotCache
	seerrU seerrUsers
	alerts alertState
	news   watcher
	dial   irc.DialFunc // tests connect through this
}

// New returns a manager; start it with Run.
func New(d Deps) *Manager {
	return &Manager{d: d, bots: map[int64]*bot{}, subs: map[chan []BotStatus]struct{}{}}
}

// BotView is a bot as the API shows it: secrets only say whether they're set.
type BotView struct {
	ID      int64           `json:"id"`
	Name    string          `json:"name"`
	Enabled bool            `json:"enabled"`
	Config  BotConfig       `json:"config"`
	Secrets map[string]bool `json:"secrets" doc:"Which secrets have a value"`
}

// ErrNotFound is returned for a bot or user that doesn't exist.
var ErrNotFound = errors.New("no such bot or user")

// InputError is a request the API should refuse with a 422.
type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

func inputErr(format string, a ...any) error { return &InputError{fmt.Sprintf(format, a...)} }

// Run loads the bots, starts the enabled ones and the alert watchers, and
// stops every bot (each sends QUIT) when ctx ends.
func (m *Manager) Run(ctx context.Context) {
	m.mu.Lock()
	m.ctx = ctx
	m.mu.Unlock()
	rows, err := m.d.Store.ChatBots(ctx)
	if err != nil {
		slog.Error("chat: load bots", "err", err)
	}
	for _, r := range rows {
		b, err := m.load(ctx, r)
		if err != nil {
			slog.Error("chat: load bot", "bot", r.Name, "err", err)
			continue
		}
		m.mu.Lock()
		m.bots[b.id] = b
		m.mu.Unlock()
		if b.enabled {
			b.start(ctx)
		}
	}
	go m.publish(ctx)
	go m.watch(ctx)
	<-ctx.Done()
	m.mu.Lock()
	bots := make([]*bot, 0, len(m.bots))
	for _, b := range m.bots {
		bots = append(bots, b)
	}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, b := range bots {
		wg.Go(b.stop)
	}
	wg.Wait()
}

// load builds a bot from its row, with its users.
func (m *Manager) load(ctx context.Context, r store.ChatBot) (*bot, error) {
	cfg := DefaultConfig()
	if err := json.Unmarshal([]byte(r.Config), &cfg); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	sec, err := m.openSecrets(r.ID, r.Secrets)
	if err != nil {
		return nil, err
	}
	b := newBot(m, r.ID, r.Name, r.Enabled, cfg, sec)
	if err := b.loadUsers(ctx); err != nil {
		return nil, err
	}
	return b, nil
}

func (m *Manager) bot(id int64) (*bot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.bots[id]
	if b == nil {
		return nil, ErrNotFound
	}
	return b, nil
}

// Bots lists every bot, by name.
func (m *Manager) Bots() []BotView {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]BotView, 0, len(m.bots))
	for _, b := range m.bots {
		out = append(out, b.view())
	}
	sortBy(out, func(v BotView) string { return strings.ToLower(v.Name) })
	return out
}

// Bot returns one bot.
func (m *Manager) Bot(id int64) (BotView, error) {
	b, err := m.bot(id)
	if err != nil {
		return BotView{}, err
	}
	return b.view(), nil
}

// Create adds a bot, and starts it when enabled. Bots need Seerr, since
// every bot user is linked to a Seerr user.
func (m *Manager) Create(ctx context.Context, name string, enabled bool, cfg BotConfig, sec map[string]*string) (BotView, error) {
	if err := checkName(name); err != nil {
		return BotView{}, err
	}
	if err := cfg.Validate(); err != nil {
		return BotView{}, &InputError{err.Error()}
	}
	if _, err := m.d.Seerr.Users(ctx); err != nil {
		return BotView{}, inputErr("set up Seerr first (Settings → Requests): each bot user makes requests as a Seerr user. %v", err)
	}
	plain, err := mergeSecrets(cfg, nil, sec)
	if err != nil {
		return BotView{}, &InputError{err.Error()}
	}
	raw, _ := json.Marshal(cfg)
	id, err := m.d.Store.CreateChatBot(ctx, store.ChatBot{Name: name, Enabled: enabled, Config: string(raw), Secrets: "{}"})
	if errors.Is(err, store.ErrExists) {
		return BotView{}, inputErr("there's already a bot called %s", name)
	} else if err != nil {
		return BotView{}, fmt.Errorf("save bot: %w", err)
	}
	if err := m.d.Store.UpdateChatBot(ctx, store.ChatBot{ID: id, Name: name, Enabled: enabled, Config: string(raw), Secrets: m.sealSecrets(id, plain)}); err != nil {
		return BotView{}, fmt.Errorf("save bot secrets: %w", err)
	}
	b := newBot(m, id, name, enabled, cfg, plain)
	m.mu.Lock()
	m.bots[id] = b
	run := m.ctx
	m.mu.Unlock()
	if enabled && run != nil {
		b.start(run)
	}
	return b.view(), nil
}

// Outcomes of saving a bot, for the UI.
const (
	Applied      = "applied"      // changed in place
	Reconnecting = "reconnecting" // the change needed a new connection
	Started      = "started"
	Stopped      = "stopped"
)

// Update saves a bot's settings and applies them to the running bot, in
// place where IRC allows and with a reconnect where it doesn't.
func (m *Manager) Update(ctx context.Context, id int64, name string, enabled bool, cfg BotConfig, sec map[string]*string) (BotView, string, error) {
	b, err := m.bot(id)
	if err != nil {
		return BotView{}, "", err
	}
	if err := checkName(name); err != nil {
		return BotView{}, "", err
	}
	if err := cfg.Validate(); err != nil {
		return BotView{}, "", &InputError{err.Error()}
	}
	b.mu.Lock()
	oldSec := b.secrets
	b.mu.Unlock()
	plain, err := mergeSecrets(cfg, oldSec, sec)
	if err != nil {
		return BotView{}, "", &InputError{err.Error()}
	}
	raw, _ := json.Marshal(cfg)
	err = m.d.Store.UpdateChatBot(ctx, store.ChatBot{ID: id, Name: name, Enabled: enabled, Config: string(raw), Secrets: m.sealSecrets(id, plain)})
	switch {
	case errors.Is(err, store.ErrExists):
		return BotView{}, "", inputErr("there's already a bot called %s", name)
	case errors.Is(err, store.ErrNotFound):
		return BotView{}, "", ErrNotFound
	case err != nil:
		return BotView{}, "", fmt.Errorf("save bot: %w", err)
	}
	m.mu.Lock()
	run := m.ctx
	m.mu.Unlock()
	outcome := b.apply(run, name, enabled, cfg, plain)
	return b.view(), outcome, nil
}

// Delete stops a bot (it quits) and removes it with its users and log.
func (m *Manager) Delete(ctx context.Context, id int64) error {
	b, err := m.bot(id)
	if err != nil {
		return err
	}
	if err := m.d.Store.DeleteChatBot(ctx, id); err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("delete bot: %w", err)
	}
	m.mu.Lock()
	delete(m.bots, id)
	m.mu.Unlock()
	b.stop()
	return nil
}

// Copy adds a turned-off copy of a bot's settings, without its secrets or
// users, to set up the same bot on another network.
func (m *Manager) Copy(ctx context.Context, id int64) (BotView, error) {
	b, err := m.bot(id)
	if err != nil {
		return BotView{}, err
	}
	v := b.view()
	for i := 1; ; i++ {
		name := v.Name + " copy"
		if i > 1 {
			name = fmt.Sprintf("%s copy %d", v.Name, i)
		}
		out, err := m.Create(ctx, name, false, v.Config, nil)
		var ie *InputError
		if errors.As(err, &ie) && strings.HasPrefix(ie.Message, "there's already") && i < 20 {
			continue
		}
		return out, err
	}
}

// Jump moves a bot to another of its servers (the next one when server
// is empty); Reconnect reconnects it to the same one.
func (m *Manager) Jump(id int64, server string) error {
	b, err := m.bot(id)
	if err != nil {
		return err
	}
	c, err := b.running(m)
	if c == nil {
		return err
	}
	return c.Jump(server)
}

func (m *Manager) Reconnect(id int64) error {
	b, err := m.bot(id)
	if err != nil {
		return err
	}
	c, err := b.running(m)
	if c != nil {
		c.Reconnect()
	}
	return err
}

// running is the bot's client. A bot that's turned on but not running is
// started, and then there's nothing more to do.
func (b *bot) running(m *Manager) (*irc.Client, error) {
	if c := b.irc(); c != nil {
		return c, nil
	}
	b.mu.Lock()
	on := b.enabled
	b.mu.Unlock()
	m.mu.Lock()
	run := m.ctx
	m.mu.Unlock()
	if !on {
		return nil, inputErr("the bot is turned off: turn it on first")
	}
	if run == nil {
		return nil, inputErr("dockarr is still starting")
	}
	b.start(run)
	return nil, nil
}

// VPNProxy says why bots can't connect through Gluetun's proxy, or nil when they can.
func (m *Manager) VPNProxy(ctx context.Context) error {
	_, _, _, err := m.d.System.GluetunProxy(ctx)
	return err
}

// gluetunDial connects through Gluetun's HTTP proxy, looked up on every
// attempt so the bot picks the proxy up once it's turned on and applied.
func (m *Manager) gluetunDial(ctx context.Context, network, addr string) (net.Conn, error) {
	open, user, pass, err := m.d.System.GluetunProxy(ctx)
	if err != nil {
		return nil, fmt.Errorf("through the VPN: %w", err)
	}
	conn, err := irc.HTTPProxyVia(open, user, pass, 300*time.Millisecond)(ctx, network, addr)
	if err != nil {
		return nil, fmt.Errorf("through the VPN: %w", err)
	}
	return conn, nil
}

// RawLog is a bot's last lines sent and received, with secrets hidden.
func (m *Manager) RawLog(id int64) ([]irc.RawLine, error) {
	b, err := m.bot(id)
	if err != nil {
		return nil, err
	}
	if c := b.irc(); c != nil {
		return c.RawLog(), nil
	}
	return []irc.RawLine{}, nil
}

// Audit is a bot's newest state-changing commands.
func (m *Manager) Audit(ctx context.Context, id int64, limit int) ([]store.ChatAudit, error) {
	if _, err := m.bot(id); err != nil {
		return nil, err
	}
	return m.d.Store.ChatAuditLog(ctx, id, limit)
}

// Alert posts a dockarr alert to the channels that take its category.
// Alerts about the bots themselves (Topic "chat") aren't posted to IRC.
func (m *Manager) Alert(msg notify.Message) {
	if msg.Topic == TopicChat || msg.Kind == notify.Test {
		return
	}
	m.post(categoryOf(msg), msg)
}

// TopicChat marks the bots' own problems, which go to Discord and Pushover.
const TopicChat = "chat"

// ownProblem tells Discord and Pushover about a bot's problem, once, and
// when it's over.
func (m *Manager) ownProblem(name, text string, ok bool) {
	if m.d.Notify == nil {
		return
	}
	kind := notify.Problem
	if ok {
		kind = notify.Fixed
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := m.d.Notify(ctx, notify.Message{Kind: kind, Topic: TopicChat, Title: "IRC bot " + name, Text: text}); err != nil {
			slog.Warn("chat: notification not sent", "bot", name, "err", err)
		}
	}()
}

func checkName(name string) error {
	if strings.TrimSpace(name) == "" || len(name) > 50 || !singleLine(name) {
		return inputErr("give the bot a name of up to 50 characters")
	}
	return nil
}

// seerrUsers caches Seerr's users for a few minutes, to check links.
type seerrUsers struct {
	mu    sync.Mutex
	users []requests.SeerrUser
	at    time.Time
}

// SeerrUsers lists Seerr's users, for linking bot users to.
func (m *Manager) SeerrUsers(ctx context.Context) ([]requests.SeerrUser, error) {
	c := &m.seerrU
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.at) < 2*time.Minute && c.users != nil {
		return c.users, nil
	}
	users, err := m.d.Seerr.Users(ctx)
	if err != nil {
		return nil, err
	}
	c.users, c.at = users, time.Now()
	return users, nil
}
