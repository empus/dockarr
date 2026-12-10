package irc

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/irctext"
)

// Say sends text to a channel or nick: as NOTICE when notice is set, split
// into lines that fit, at priority p.
func (c *Client) Say(target, text string, p Priority, notice bool) {
	cmd := "PRIVMSG"
	if notice {
		cmd = "NOTICE"
	}
	for _, line := range irctext.Split(text, c.budget(cmd, target)) {
		if line != "" {
			c.send(p, target, cmd+" "+target+" :"+line)
		}
	}
}

// Raw queues one raw line, such as MODE or KICK.
func (c *Client) Raw(p Priority, line string) { c.send(p, "", line) }

// budget is how many bytes of text fit in one message to target, after the
// prefix the server adds (":nick!ident@host ") and the command.
func (c *Client) budget(cmd, target string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	ident, host := c.me.ident, c.me.host
	if ident == "" {
		ident = "~" + c.cfg.Ident
	}
	if host == "" {
		host = strings.Repeat("h", 63)
	}
	prefix := len(":" + c.nick + "!" + ident + "@" + host + " ")
	return 512 - 2 - prefix - len(cmd+" "+target+" :")
}

// TakeDropped returns how many alerts each target missed while the queue
// was full, and resets the counts.
func (c *Client) TakeDropped() map[string]int { return c.q.takeDropped() }

// Update applies a new configuration. Nick, channels, flood limits and
// messages change in place; reconnect asks for a new connection for
// changes that need one (servers, TLS, SASL, ident, realname, route).
func (c *Client) Update(cfg Config, reconnect bool) {
	if cfg.Flood.Every == 0 {
		cfg.Flood = DefaultFlood
	}
	c.mu.Lock()
	old := c.cfg
	c.cfg = cfg
	connected := c.st.State == Connected
	nick := c.nick
	c.st.Route = cfg.Route
	var part []string
	for _, ch := range old.Channels {
		if _, keep := c.channelConfig(ch.Name); !keep {
			part = append(part, ch.Name)
			delete(c.chans, c.is.fold(ch.Name))
		}
	}
	for _, ch := range cfg.Channels {
		f := c.is.fold(ch.Name)
		if c.chans[f] == nil {
			c.chans[f] = &channel{name: ch.Name, users: map[string]string{}}
		} else if !c.chans[f].joined {
			c.chans[f].retry = time.Time{}
		}
	}
	c.mu.Unlock()
	c.q.setFlood(cfg.Flood)
	c.raw.setSecrets(cfg.Secrets)
	if reconnect {
		c.Reconnect()
		return
	}
	if !connected {
		return
	}
	for _, name := range part {
		c.send(Control, "", "PART "+name+" :Removed from my channels")
	}
	if !strings.EqualFold(nick, cfg.Nick) && cfg.Nick != old.Nick {
		c.send(Control, "", "NICK "+cfg.Nick)
	}
	c.joinAll()
}

// Nick is the bot's current nick.
func (c *Client) Nick() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.nick
}

// Same reports whether two nicks or channels are the same on this network.
func (c *Client) Same(a, b string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.is.fold(a) == c.is.fold(b)
}

// Prefixes are a nick's mode prefixes in a channel ("@", "+", "@+"), and
// whether the nick is in it.
func (c *Client) Prefixes(channel, nick string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := c.chans[c.is.fold(channel)]
	if ch == nil || !ch.joined {
		return "", false
	}
	p, ok := ch.users[c.is.fold(nick)]
	return p, ok
}

// NoColour reports whether a channel blocks colour and formatting (+c).
func (c *Client) NoColour(channel string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := c.chans[c.is.fold(channel)]
	return ch != nil && strings.Contains(ch.modes, "c")
}

// IsOp reports whether the bot has op (or higher) in a channel.
func (c *Client) IsOp(channel string) bool {
	p, ok := c.Prefixes(channel, c.Nick())
	return ok && strings.ContainsAny(p, "~&@")
}

// Joined lists the channels the bot is in.
func (c *Client) Joined() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, ch := range c.chans {
		if ch.joined {
			out = append(out, ch.name)
		}
	}
	slices.Sort(out)
	return out
}

// Online reports whether nick shares a channel with the bot.
func (c *Client) Online(nick string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.users[c.is.fold(nick)]
	return ok
}

// NickOfAccount finds a nick logged in to account in the bot's channels.
func (c *Client) NickOfAccount(account string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, u := range c.users {
		if u.account != "" && u.account != "*" && strings.EqualFold(u.account, account) {
			return u.nick, true
		}
	}
	return "", false
}

// BanMask is the mask to ban nick with: their account (an extban) when the
// server supports one and they're logged in, else *!*@host.
func (c *Client) BanMask(nick string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	u := c.users[c.is.fold(nick)]
	if u == nil {
		return "", fmt.Errorf("%s isn't in any of my channels", nick)
	}
	if u.account != "" && u.account != "*" {
		if m := c.is.accountExtban(u.account); m != "" {
			return m, nil
		}
	}
	if u.host == "" {
		return "", fmt.Errorf("I don't know %s's host yet", nick)
	}
	return "*!*@" + u.host, nil
}

// LookupAccount asks the server which account nick is logged in to, for a
// message whose sender's account the client couldn't tell. It returns ""
// when they aren't logged in, and false when it couldn't find out.
// accountFresh is how long a looked-up account is trusted on a server
// without account-notify, which doesn't say when someone logs in or out.
const accountFresh = time.Minute

func (c *Client) LookupAccount(ctx context.Context, nick string) (string, bool) {
	ch := make(chan string, 1)
	c.mu.Lock()
	f := c.is.fold(nick)
	if u := c.users[f]; u != nil && u.account != "" && (c.enabled["account-notify"] || time.Since(u.checked) < accountFresh) {
		c.mu.Unlock()
		return strings.TrimPrefix(u.account, "*"), true
	}
	c.lookups[f] = append(c.lookups[f], ch)
	whox := c.is.whox
	c.mu.Unlock()
	if whox {
		c.send(Control, "", fmt.Sprintf("WHO %s %%tnuhaf,%s", nick, whoxToken))
	} else {
		c.send(Control, "", "WHOIS "+nick)
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	select {
	case a, ok := <-ch:
		return strings.TrimPrefix(a, "*"), ok
	case <-ctx.Done():
		return "", false
	}
}

// answerLookup gives waiting lookups nick's account.
func (c *Client) answerLookup(nick, account string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.is.fold(nick)
	for _, ch := range c.lookups[f] {
		ch <- account
	}
	delete(c.lookups, f)
}

// finishLookup ends lookups the server answered without an account: the
// user isn't logged in.
func (c *Client) finishLookup(nick string) { c.answerLookup(nick, "*") }
