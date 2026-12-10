package irc

import (
	"fmt"
	"strings"
	"time"

	"github.com/ergochat/irc-go/ircmsg"
)

// whoxToken marks the WHOX replies the client asked for.
const whoxToken = "152"

// joinAll joins every configured channel the bot isn't in.
func (c *Client) joinAll() {
	c.mu.Lock()
	var lines []string
	for _, cfg := range c.cfg.Channels {
		ch := c.chans[c.is.fold(cfg.Name)]
		if ch == nil || ch.joined || time.Now().Before(ch.retry) {
			continue
		}
		lines = append(lines, joinLine(cfg))
	}
	c.mu.Unlock()
	for _, l := range lines {
		c.send(Control, "", l)
	}
}

func joinLine(ch Channel) string {
	if ch.Key != "" {
		return "JOIN " + ch.Name + " " + ch.Key
	}
	return "JOIN " + ch.Name
}

// channelConfig returns the configuration of a channel the bot should be in.
// Call with mu held.
func (c *Client) channelConfig(name string) (Channel, bool) {
	for _, ch := range c.cfg.Channels {
		if c.is.fold(ch.Name) == c.is.fold(name) {
			return ch, true
		}
	}
	return Channel{}, false
}

// retryJoin tries a channel again after its backoff: 30s, 1m, 2m… 10m.
func (c *Client) retryJoin(name string) {
	c.mu.Lock()
	ch := c.chans[c.is.fold(name)]
	if ch == nil {
		c.mu.Unlock()
		return
	}
	ch.tries++
	d := min(30*time.Second<<min(ch.tries-1, 5), 10*time.Minute)
	ch.retry = time.Now().Add(d)
	c.mu.Unlock()
	time.AfterFunc(d+time.Second, func() {
		c.mu.Lock()
		ok := c.st.State == Connected
		c.mu.Unlock()
		if ok {
			c.joinAll()
		}
	})
}

func (c *Client) join(m *ircmsg.Message) {
	if len(m.Params) == 0 {
		return
	}
	name, nick := m.Params[0], m.Nick()
	nuh, _ := m.NUH()
	c.mu.Lock()
	folded := c.is.fold(nick)
	self := folded == c.is.fold(c.nick)
	u := c.users[folded]
	if u == nil {
		u = &user{nick: nick}
		c.users[folded] = u
	}
	u.ident, u.host = nuh.User, nuh.Host
	if len(m.Params) >= 2 && c.enabled["extended-join"] {
		u.account, u.checked = m.Params[1], time.Now()
	}
	ch := c.chans[c.is.fold(name)]
	whox := c.is.whox
	if self {
		c.me.ident, c.me.host = nuh.User, nuh.Host
	}
	if ch != nil {
		ch.users[folded] = ""
		if self {
			ch.joined, ch.why, ch.tries, ch.retry = true, "", 0, time.Time{}
		}
	}
	account := strings.TrimPrefix(u.account, "*")
	known := u.account != ""
	c.mu.Unlock()
	switch {
	case ch == nil:
	case self:
		// Learn everyone's account (WHOX) or at least host (WHO).
		c.send(Control, "", "MODE "+name)
		if whox {
			c.send(Control, "", fmt.Sprintf("WHO %s %%tnuhaf,%s", name, whoxToken))
		} else {
			c.send(Control, "", "WHO "+name)
		}
		c.event(Event{Kind: EvJoined, Channel: name})
	default:
		e := Event{Kind: EvUserJoined, Channel: name, Nick: nick}
		if known {
			e.Account = account
		}
		c.event(e)
	}
}

func (c *Client) part(nick, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := c.chans[c.is.fold(name)]
	if ch == nil {
		return
	}
	if c.is.fold(nick) == c.is.fold(c.nick) {
		ch.joined, ch.users = false, map[string]string{}
		return
	}
	delete(ch.users, c.is.fold(nick))
	c.forgetIfGone(c.is.fold(nick))
}

// forgetIfGone drops a user the bot no longer shares a channel with. Call
// with mu held.
func (c *Client) forgetIfGone(folded string) {
	for _, ch := range c.chans {
		if _, ok := ch.users[folded]; ok {
			return
		}
	}
	delete(c.users, folded)
}

func (c *Client) kicked(m *ircmsg.Message) {
	if len(m.Params) < 2 {
		return
	}
	name, victim := m.Params[0], m.Params[1]
	c.mu.Lock()
	self := c.is.fold(victim) == c.is.fold(c.nick)
	c.mu.Unlock()
	c.part(victim, name)
	if !self {
		return
	}
	c.mu.Lock()
	if ch := c.chans[c.is.fold(name)]; ch != nil {
		ch.why = fmt.Sprintf("kicked by %s: %s", m.Nick(), last(m))
	}
	c.mu.Unlock()
	c.event(Event{Kind: EvKicked, Channel: name, Nick: m.Nick(), Text: last(m)})
	time.AfterFunc(10*time.Second, c.joinAll)
}

func (c *Client) quit(nick string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.is.fold(nick)
	for _, ch := range c.chans {
		delete(ch.users, f)
	}
	delete(c.users, f)
}

func (c *Client) nickChange(m *ircmsg.Message) {
	old, nick := m.Nick(), first(m)
	c.mu.Lock()
	fo, fn := c.is.fold(old), c.is.fold(nick)
	if fo == c.is.fold(c.nick) {
		c.nick = nick
	}
	if u := c.users[fo]; u != nil {
		delete(c.users, fo)
		u.nick = nick
		c.users[fn] = u
	}
	for _, ch := range c.chans {
		if p, ok := ch.users[fo]; ok {
			delete(ch.users, fo)
			ch.users[fn] = p
		}
	}
	c.mu.Unlock()
}

// mode tracks channel prefix modes (op, voice) as they change.
func (c *Client) mode(m *ircmsg.Message) {
	if len(m.Params) < 2 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := c.chans[c.is.fold(m.Params[0])]
	if ch == nil {
		return
	}
	args := m.Params[2:]
	adding := true
	for i := 0; i < len(m.Params[1]); i++ {
		mc := m.Params[1][i]
		switch mc {
		case '+':
			adding = true
			continue
		case '-':
			adding = false
			continue
		}
		if !c.is.modeArgs(mc, adding) {
			ch.modes = strings.ReplaceAll(ch.modes, string(mc), "")
			if adding {
				ch.modes += string(mc)
			}
			continue
		}
		if len(args) == 0 {
			continue
		}
		arg := args[0]
		args = args[1:]
		sym, ok := c.is.prefix[mc]
		if !ok {
			continue
		}
		f := c.is.fold(arg)
		p := strings.ReplaceAll(ch.users[f], string(sym), "")
		if adding {
			p = c.sortPrefixes(p + string(sym))
		}
		ch.users[f] = p
	}
}

// sortPrefixes orders prefix symbols highest first. Call with mu held.
func (c *Client) sortPrefixes(p string) string {
	var b strings.Builder
	for i := 0; i < len(c.is.order); i++ {
		if strings.IndexByte(p, c.is.order[i]) >= 0 {
			b.WriteByte(c.is.order[i])
		}
	}
	return b.String()
}

// names reads RPL_NAMREPLY: prefixes and, with userhost-in-names, hosts.
func (c *Client) names(m *ircmsg.Message) {
	if len(m.Params) < 4 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := c.chans[c.is.fold(m.Params[2])]
	if ch == nil {
		return
	}
	for _, entry := range strings.Fields(m.Params[3]) {
		i := 0
		for i < len(entry) && strings.IndexByte(c.is.order, entry[i]) >= 0 {
			i++
		}
		prefixes, nuh := entry[:i], entry[i:]
		nick, rest, _ := strings.Cut(nuh, "!")
		f := c.is.fold(nick)
		ch.users[f] = c.sortPrefixes(prefixes)
		u := c.users[f]
		if u == nil {
			u = &user{nick: nick}
			c.users[f] = u
		}
		if ident, host, ok := strings.Cut(rest, "@"); ok {
			u.ident, u.host = ident, host
		}
	}
}

// whox reads a WHOX reply to the %tnuhaf query.
func (c *Client) whox(m *ircmsg.Message) {
	if len(m.Params) < 7 || m.Params[1] != whoxToken {
		return
	}
	// Servers answer in a fixed order, whatever the order asked for:
	// token, user, host, nick, flags, account.
	ident, host, nick, account := m.Params[2], m.Params[3], m.Params[4], m.Params[6]
	if account == "0" {
		account = "*"
	}
	c.mu.Lock()
	f := c.is.fold(nick)
	u := c.users[f]
	if u == nil {
		u = &user{nick: nick}
		c.users[f] = u
	}
	u.ident, u.host, u.account, u.checked = ident, host, account, time.Now()
	if f == c.is.fold(c.nick) {
		c.me.ident, c.me.host = ident, host
	}
	c.mu.Unlock()
	c.answerLookup(nick, account)
}

// who reads a plain WHO reply: channel user host server nick flags.
func (c *Client) who(m *ircmsg.Message) {
	if len(m.Params) < 6 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.is.fold(m.Params[5])
	if u := c.users[f]; u != nil {
		u.ident, u.host = m.Params[2], m.Params[3]
	}
	if f == c.is.fold(c.nick) {
		c.me.ident, c.me.host = m.Params[2], m.Params[3]
	}
}

// setAccount records a user's account ("*" or "" when logged out).
// whoisIdentified tracks a WHOIS reply about nick: 307 (identified for the
// nick), 330 (logged in to a named account) or 318 (the end). At the end it
// forgets the WHOIS and reports whether a 307 came without a 330.
func (c *Client) whoisIdentified(nick, reply string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.is.fold(nick)
	was, seen := c.identified[f]
	switch reply {
	case "307":
		if !seen {
			c.identified[f] = true
		}
	case "330":
		c.identified[f] = false
	default:
		delete(c.identified, f)
	}
	return was
}

func (c *Client) setAccount(nick, account string) {
	if account == "" {
		account = "*"
	}
	c.mu.Lock()
	u := c.users[c.is.fold(nick)]
	changed := u != nil && u.account != account
	if u != nil {
		u.account, u.checked = account, time.Now()
	}
	c.mu.Unlock()
	c.answerLookup(nick, account)
	if changed {
		c.event(Event{Kind: EvAccount, Nick: nick, Account: strings.TrimPrefix(account, "*")})
	}
}

func (c *Client) chghost(nick, ident, host string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if u := c.users[c.is.fold(nick)]; u != nil {
		u.ident, u.host = ident, host
	}
	if c.is.fold(nick) == c.is.fold(c.nick) {
		c.me.ident, c.me.host = ident, host
	}
}

// setModes records a channel's modes from RPL_CHANNELMODEIS.
func (c *Client) setModes(name, modes string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := c.chans[c.is.fold(name)]
	if ch == nil {
		return
	}
	ch.modes = ""
	for i := 0; i < len(modes); i++ {
		if modes[i] != '+' && !c.is.modeArgs(modes[i], true) {
			ch.modes += string(modes[i])
		}
	}
}

func (c *Client) setTopic(name, topic string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ch := c.chans[c.is.fold(name)]; ch != nil {
		ch.topic = topic
	}
}

// joinFailed records why a join failed, sends the invite or unban command
// configured for it, and tries again later.
func (c *Client) joinFailed(m *ircmsg.Message) {
	if len(m.Params) < 2 {
		return
	}
	name := m.Params[1]
	why := map[string]string{
		"403": "no such channel", "405": "in too many channels", "471": "the channel is full (+l)",
		"473": "invite only (+i)", "474": "banned (+b)", "475": "wrong channel key (+k)",
		"477": "needs a registered nick (+r): set up SASL or a services login", "489": "needs a secure connection",
	}[m.Command]
	c.mu.Lock()
	cfg, ok := c.channelConfig(name)
	if ch := c.chans[c.is.fold(name)]; ok && ch != nil {
		ch.why = why
	}
	c.mu.Unlock()
	if !ok {
		return
	}
	switch {
	case m.Command == "473" && cfg.InviteCmd != "":
		c.send(Control, "", cfg.InviteCmd)
	case m.Command == "474" && cfg.UnbanCmd != "":
		c.send(Control, "", cfg.UnbanCmd)
	}
	c.event(Event{Kind: EvJoinFailed, Channel: name, Text: why})
	c.retryJoin(name)
}

// invited joins a configured channel the bot was invited to; invitations to
// other channels are ignored.
func (c *Client) invited(m *ircmsg.Message) {
	if len(m.Params) < 2 {
		return
	}
	c.mu.Lock()
	self := c.is.fold(m.Params[0]) == c.is.fold(c.nick)
	cfg, ok := c.channelConfig(m.Params[1])
	if ch := c.chans[c.is.fold(m.Params[1])]; ok && ch != nil {
		ch.retry = time.Time{}
	}
	c.mu.Unlock()
	if self && ok {
		c.send(Control, "", joinLine(cfg))
	}
}
