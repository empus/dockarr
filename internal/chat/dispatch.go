package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/irc"
	t "github.com/empus/dockarr/internal/irctext"
	"github.com/empus/dockarr/internal/store"
)

// maxCommand is the longest command accepted, in bytes.
const maxCommand = 400

// alwaysAllowed are commands anyone may run whatever the bot's settings.
var alwaysAllowed = []string{"more", "whoami"}

// onMessage handles a message in its own goroutine, so a slow command never
// holds up reading from the server.
func (b *bot) onMessage(msg irc.Msg) {
	if msg.Bot || msg.Notice {
		return // never answer bots or notices: that's how bot loops start
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("chat: command crashed", "bot", b.name, "panic", r)
			}
		}()
		b.dispatch(msg)
	}()
}

func (b *bot) dispatch(msg irc.Msg) {
	client := b.irc()
	if client == nil {
		return
	}
	b.mu.Lock()
	cfg := b.cfg
	b.mu.Unlock()
	text := strings.TrimSpace(msg.Text)
	var chcfg *ChannelConfig
	channel := ""
	if !msg.Private {
		channel = msg.Target
		for i := range cfg.Channels {
			if client.Same(cfg.Channels[i].Name, channel) {
				chcfg = &cfg.Channels[i]
			}
		}
		if chcfg == nil {
			return
		}
	}
	if b.confirmed(client, msg, text, channel) {
		return
	}
	line, ok := commandLine(text, msg.Private, chcfg, cfg, client.Nick())
	if !ok || line == "" {
		return
	}
	if len(line) > maxCommand {
		if msg.Private {
			client.Say(msg.Nick, t.Problem+" That's too long.", irc.Reply, false)
		}
		return
	}
	if ok, warn := b.allow(msg.Nick); !ok {
		if warn {
			client.Say(msg.Nick, t.Wait+" Slow down: I take one command every two seconds.", irc.Reply, true)
		}
		return
	}
	name, rest, _ := strings.Cut(line, " ")
	rest = strings.TrimSpace(rest)
	cmd := lookup(name)
	notice := func(s string) { client.Say(msg.Nick, s, irc.Reply, true) }
	if cmd == nil {
		if s := suggest(name); s != "" {
			notice(fmt.Sprintf("%s Unknown command %q. Did you mean %s?", t.Unknown, t.Clean(name, 30), t.B(s)))
		} else if msg.Private {
			notice(t.Unknown + " Unknown command. Try " + t.B("help") + ".")
		}
		return
	}
	if chcfg != nil {
		switch chcfg.Commands {
		case PolicyNone:
			return
		case PolicyRead:
			if cmd.Changes {
				notice(t.Problem + " " + t.B(cmd.Name) + " isn't allowed in " + channel + ". Ask me in a private message.")
				return
			}
		}
		if cmd.Private {
			notice(t.Shield + " " + t.B(cmd.Name) + " works only in a private message: /msg " + client.Nick() + " " + cmd.Name)
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	user, role := b.identify(ctx, client, msg)
	if !permitted(cmd, role, cfg) {
		if role == Anyone {
			notice(t.Shield + " Only my users can use " + t.B(cmd.Name) + ". " + t.B("whoami") + " shows how I see you.")
		} else {
			notice(fmt.Sprintf("%s %s needs the %s role; you're %s.", t.Shield, t.B(cmd.Name), cmd.Role, role))
		}
		return
	}
	c := &call{ctx: ctx, b: b, client: client, msg: msg, user: user, role: role, cmd: cmd, args: strings.Fields(rest),
		rest: rest, channel: channel, chcfg: chcfg, cfg: cfg}
	var err error
	ran := len(c.args) > 0 || !needsArgs(cmd)
	if ran {
		err = cmd.run(c)
	} else {
		explain(c, cmd)
	}
	if err != nil {
		c.head, c.items = []string{t.Problem + " " + friendly(err)}, nil
	}
	c.send()
	b.mu.Lock()
	b.stats.Commands++
	b.mu.Unlock()
	if cmd.Changes && ran {
		b.audit(c, line, err)
	}
}

// needsArgs reports whether cmd does nothing without arguments: its usage
// starts with a required one, or it's the user command's subcommands.
func needsArgs(cmd *Command) bool {
	return strings.HasPrefix(cmd.Usage, "<") || cmd.Name == "user"
}

// permitted reports whether role may run cmd on this bot.
func permitted(cmd *Command, role Role, cfg BotConfig) bool {
	switch {
	case slices.Contains(alwaysAllowed, cmd.Name):
		return true
	case role == Anyone:
		return anyoneMay(cmd, cfg)
	}
	return role >= cmd.Role
}

// anyoneMay reports whether the bot lets anyone run cmd. Only commands for
// users that change nothing can be opened up.
func anyoneMay(cmd *Command, cfg BotConfig) bool {
	return !cmd.Changes && cmd.Role <= RoleUser && slices.Contains(cfg.AnyoneMay, cmd.Name)
}

var urlRe = regexp.MustCompile(`\b[a-z]+://\S+`)

// friendly is an error as users see it: one line, no internal addresses.
func friendly(err error) string {
	var ue *userError
	if errors.As(err, &ue) {
		return ue.msg
	}
	return t.Clean(urlRe.ReplaceAllString(err.Error(), "…"), 250)
}

// commandLine is the command in a message: after the command character in
// a channel (or the bot's nick: "dockarr: status"), and the whole message
// in private, where the command character is optional.
func commandLine(text string, private bool, ch *ChannelConfig, cfg BotConfig, nick string) (string, bool) {
	char := cfg.CommandChar
	if ch != nil && ch.CommandChar != "" {
		char = ch.CommandChar
	}
	if rest, ok := strings.CutPrefix(text, char); ok {
		return strings.TrimSpace(rest), true
	}
	for _, sep := range []string{": ", ", ", " "} {
		if len(text) > len(nick)+len(sep) && strings.EqualFold(text[:len(nick)], nick) && text[len(nick):len(nick)+len(sep)] == sep {
			return strings.TrimSpace(text[len(nick)+len(sep):]), true
		}
	}
	return text, private
}

// allow applies the command rates (3 at once and one every 2 seconds per
// user, 20 a minute in all) and reports whether nick may run a command now,
// and when they may not, whether to tell them (once, until one runs again).
func (b *bot) allow(nick string) (ok, warn bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	key := strings.ToLower(nick)
	l := b.limits[key]
	if l == nil {
		l = &limiter{rate: 0.5, burst: 3}
		b.limits[key] = l
	}
	if len(b.limits) > 500 { // forget idle people
		for k, v := range b.limits {
			if now.Sub(v.last) > 10*time.Minute {
				delete(b.limits, k)
			}
		}
	}
	if l.allow(now) && b.global.allow(now) {
		l.warned = false
		return true, false
	}
	warn = !l.warned
	l.warned = true
	return false, warn
}

// confirmed runs an action waiting for this caller's "yes".
func (b *bot) confirmed(client *irc.Client, msg irc.Msg, text, channel string) bool {
	word := strings.ToLower(strings.TrimLeft(text, "!.~@$%^&*-+=/?"))
	if word != "yes" && word != "y" {
		return false
	}
	b.mu.Lock()
	key := strings.ToLower(msg.Nick)
	p := b.pending[key]
	where := channel
	if where == "" {
		where = msg.Nick
	}
	if p == nil || time.Now().After(p.expires) || !client.Same(p.target, where) {
		b.mu.Unlock()
		return false
	}
	delete(b.pending, key)
	b.mu.Unlock()
	client.Say(where, t.Wait+" Working on it…", irc.Reply, false)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	reply := t.OK + " Done."
	if err := p.run(ctx); err != nil {
		reply = t.Problem + " " + friendly(err)
	}
	if channel != "" {
		reply = msg.Nick + ": " + reply
	}
	client.Say(where, reply, irc.Reply, false)
	return true
}

// identify finds the bot user who sent msg: by services account, or by a
// mask (weaker, so never above operator). Someone whose account can't be
// told is only matched by mask.
func (b *bot) identify(ctx context.Context, client *irc.Client, msg irc.Msg) (*BotUser, Role) {
	account, known := msg.Account, msg.AccountKnown
	if !known {
		account, known = client.LookupAccount(ctx, msg.Nick)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if known && account != "" {
		for i := range b.users {
			u := &b.users[i]
			if slices.ContainsFunc(u.Accounts, func(a string) bool { return strings.EqualFold(a, account) }) {
				r, _ := ParseRole(u.Role)
				return u, r
			}
		}
	}
	host := msg.Nick + "!" + msg.Ident + "@" + msg.Host
	for i := range b.users {
		u := &b.users[i]
		if u.Mask != "" && globMatch(u.Mask, host) {
			r, _ := ParseRole(u.Role)
			return u, min(r, RoleOperator)
		}
	}
	return nil, Anyone
}

// audit records a command that changes something.
func (b *bot) audit(c *call, line string, err error) {
	who := c.msg.Nick
	if c.user != nil {
		who = c.user.Handle + " (" + c.msg.Nick + ")"
	}
	result := "ok"
	if err != nil {
		result = friendly(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := b.m.d.Store.AddChatAudit(ctx, store.ChatAudit{BotID: b.id, Time: time.Now(), Who: who, Command: t.Clean(line, 300), Result: result}); err != nil {
		slog.Warn("chat: audit not saved", "bot", b.name, "err", err)
	}
}

// autoModes ops or voices a user who joined, or logged in, where their
// settings ask for it and the bot is an op.
func (b *bot) autoModes(e irc.Event) {
	client := b.irc()
	if client == nil {
		return
	}
	account := e.Account
	if account == "" && e.Kind == irc.EvUserJoined {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		account, _ = client.LookupAccount(ctx, e.Nick)
		cancel()
	}
	if account == "" {
		return
	}
	b.mu.Lock()
	var u *BotUser
	for i := range b.users {
		if slices.ContainsFunc(b.users[i].Accounts, func(a string) bool { return strings.EqualFold(a, account) }) {
			u = &b.users[i]
		}
	}
	var ops, voices []string
	if u != nil {
		ops, voices = slices.Clone(u.AutoOp), slices.Clone(u.AutoVoice)
	}
	b.mu.Unlock()
	for _, set := range []struct {
		chans []string
		mode  string
		sym   string
	}{{ops, "+o", "@"}, {voices, "+v", "+"}} {
		for _, ch := range set.chans {
			if e.Channel != "" && !client.Same(ch, e.Channel) {
				continue
			}
			p, in := client.Prefixes(ch, e.Nick)
			if in && client.IsOp(ch) && !strings.Contains(p, set.sym) {
				client.Raw(irc.Reply, fmt.Sprintf("MODE %s %s %s", ch, set.mode, e.Nick))
			}
		}
	}
}
