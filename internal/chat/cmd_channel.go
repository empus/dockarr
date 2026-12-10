package chat

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/irc"
	t "github.com/empus/dockarr/internal/irctext"
)

// chanArgs reads an optional leading #channel (one of the bot's), else the
// channel the command was sent in.
func chanArgs(c *call) (string, []string, error) {
	args := c.args
	ch := c.channel
	if len(args) > 0 && strings.ContainsAny(args[0][:1], "#&!+") {
		ch, args = args[0], args[1:]
	}
	if ch == "" {
		return "", nil, errorf("say which channel, e.g. %s #channel …", c.cmd.Name)
	}
	if !slices.ContainsFunc(c.cfg.Channels, func(cc ChannelConfig) bool { return c.client.Same(cc.Name, ch) }) {
		return "", nil, errorf("%s isn't one of my channels", t.Clean(ch, 50))
	}
	if !c.client.IsOp(ch) {
		return "", nil, errorf("I'm not an op in %s", ch)
	}
	return ch, args, nil
}

// protected refuses to act against the bot itself, or a bot user whose
// role isn't below the caller's.
func (c *call) protected(nick string) error {
	if c.client.Same(nick, c.client.Nick()) {
		return errorf("not against myself")
	}
	acct, ok := c.client.LookupAccount(c.ctx, nick)
	if !ok || acct == "" {
		return nil
	}
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	for _, u := range c.b.users {
		if slices.ContainsFunc(u.Accounts, func(a string) bool { return strings.EqualFold(a, acct) }) {
			if r, _ := ParseRole(u.Role); r >= c.role {
				return errorf("%s is %s, not below you", nick, u.Role)
			}
		}
	}
	return nil
}

func modeCmd(mode string) func(*call) error {
	return func(c *call) error {
		ch, args, err := chanArgs(c)
		if err != nil {
			return err
		}
		nick := c.msg.Nick
		if len(args) > 0 {
			nick = args[0]
		}
		if !validNick(nick) {
			return errorf("%q isn't a nick", t.Clean(nick, 30))
		}
		if _, in := c.client.Prefixes(ch, nick); !in {
			return errorf("%s isn't in %s", nick, ch)
		}
		if mode[0] == '-' && !c.client.Same(nick, c.msg.Nick) {
			if err := c.protected(nick); err != nil {
				return err
			}
		}
		c.client.Raw(irc.Reply, fmt.Sprintf("MODE %s %s %s", ch, mode, nick))
		return nil
	}
}

func validNick(s string) bool { return nickRe.MatchString(s) && len(s) <= 50 }

func cmdInvite(c *call) error {
	ch, args, err := chanArgs(c)
	if err != nil {
		return err
	}
	if len(args) != 1 || !validNick(args[0]) {
		return errorf("invite [#channel] <nick>")
	}
	c.client.Raw(irc.Reply, fmt.Sprintf("INVITE %s %s", args[0], ch))
	c.say(t.OK + " Invited " + args[0] + " to " + ch + ".")
	return nil
}

func cmdKick(c *call) error {
	ch, args, err := chanArgs(c)
	if err != nil {
		return err
	}
	if len(args) == 0 || !validNick(args[0]) {
		return errorf("kick [#channel] <nick> [reason]")
	}
	nick := args[0]
	if err := c.protected(nick); err != nil {
		return err
	}
	reason := t.Clean(strings.Join(args[1:], " "), 200)
	if reason == "" {
		reason = "Requested by " + c.msg.Nick
	}
	c.client.Raw(irc.Reply, fmt.Sprintf("KICK %s %s :%s", ch, nick, reason))
	return nil
}

func cmdTopic(c *call) error {
	ch, args, err := chanArgs(c)
	if err != nil {
		return err
	}
	topic := t.Clean(strings.Join(args, " "), 300)
	if topic == "" {
		return errorf("topic [#channel] <topic>")
	}
	c.client.Raw(irc.Reply, fmt.Sprintf("TOPIC %s :%s", ch, topic))
	return nil
}

func cmdBan(kick bool) func(*call) error {
	return func(c *call) error {
		ch, args, err := chanArgs(c)
		if err != nil {
			return err
		}
		if len(args) == 0 {
			return errorf("%s [#channel] <nick|mask>", c.cmd.Name)
		}
		target, mask := args[0], args[0]
		if !strings.ContainsAny(target, "!@$~:") {
			if !validNick(target) {
				return errorf("%q isn't a nick or mask", t.Clean(target, 30))
			}
			if err := c.protected(target); err != nil {
				return err
			}
			if mask, err = c.client.BanMask(target); err != nil {
				return &userError{err.Error()}
			}
		} else if strings.ContainsAny(mask, " ,\r\n") || mask == "*!*@*" {
			return errorf("that mask would match everyone, or isn't one")
		}
		c.client.Raw(irc.Reply, fmt.Sprintf("MODE %s +b %s", ch, mask))
		if kick && !strings.ContainsAny(target, "!@$~:") {
			reason := t.Clean(strings.Join(args[1:], " "), 200)
			if reason == "" {
				reason = "Banned by " + c.msg.Nick
			}
			c.client.Raw(irc.Reply, fmt.Sprintf("KICK %s %s :%s", ch, target, reason))
		}
		c.say(t.OK + " Banned " + mask + " in " + ch + ".")
		return nil
	}
}

func cmdUnban(c *call) error {
	ch, args, err := chanArgs(c)
	if err != nil {
		return err
	}
	if len(args) != 1 || strings.ContainsAny(args[0], " ,") {
		return errorf("unban [#channel] <mask>")
	}
	c.client.Raw(irc.Reply, fmt.Sprintf("MODE %s -b %s", ch, args[0]))
	return nil
}

func cmdSay(action bool) func(*call) error {
	return func(c *call) error {
		if len(c.args) < 2 || !strings.ContainsAny(c.args[0][:1], "#&!+") {
			return errorf("%s <#channel> <text>", c.cmd.Name)
		}
		ch := c.args[0]
		if !slices.ContainsFunc(c.cfg.Channels, func(cc ChannelConfig) bool { return c.client.Same(cc.Name, ch) }) {
			return errorf("%s isn't one of my channels", t.Clean(ch, 50))
		}
		text := t.Clean(strings.TrimSpace(strings.TrimPrefix(c.rest, c.args[0])), 400)
		if action {
			text = "\x01ACTION " + text + "\x01"
		}
		c.client.Say(ch, text, irc.Reply, false)
		return nil
	}
}

func cmdJump(c *call) error {
	server := ""
	if len(c.args) > 0 {
		server = c.args[0]
	}
	if err := c.client.Jump(server); err != nil {
		return &userError{err.Error()}
	}
	return nil
}

func cmdReconnect(c *call) error {
	c.client.Reconnect()
	return nil
}

func cmdRestart(c *call) error {
	if len(c.args) != 1 {
		return errorf("restart <app> — health all lists them")
	}
	apps, err := c.b.m.d.System.Health(c.ctx)
	if err != nil {
		return err
	}
	app, err := findApp(apps, c.args[0])
	if err != nil {
		return err
	}
	c.ask(fmt.Sprintf("Restart %s?", app.Name), func(ctx context.Context) error {
		return c.b.m.d.System.Restart(ctx, app.ID)
	})
	return nil
}

func cmdRecheck(c *call) error {
	if !c.b.m.d.System.Recheck(c.ctx) {
		return errorf("the checks are already running, or a setup task is busy; try again in a minute")
	}
	c.say(t.OK + " Checked. " + t.B("health") + " shows what's still wrong.")
	return nil
}
