package irc

import (
	"strings"
	"time"

	"github.com/ergochat/irc-go/ircmsg"
)

// minParams is how many parameters each handled command needs; shorter
// lines are ignored.
var minParams = map[string]int{
	"001": 1, "005": 2, "396": 2, "900": 3, "330": 3, "307": 2, "318": 2, "315": 2, "332": 3, "352": 6, "353": 4, "354": 7,
	"403": 2, "405": 2, "471": 2, "473": 2, "474": 2, "475": 2, "477": 2, "489": 2,
	"CAP": 3, "NICK": 1, "JOIN": 1, "PART": 1, "KICK": 2, "MODE": 2, "TOPIC": 2, "INVITE": 2, "CHGHOST": 2,
	"BATCH": 1, "PRIVMSG": 2, "NOTICE": 2, "ACCOUNT": 1,
}

// handle acts on one line from the server.
func (c *Client) handle(m *ircmsg.Message) {
	if len(m.Params) < minParams[m.Command] {
		return
	}
	c.mu.Lock()
	c.st.Recv++
	c.mu.Unlock()
	if ok, ref := m.GetTag("batch"); ok && c.replayed(ref) {
		return
	}
	switch m.Command {
	case "PING":
		c.send(Control, "", "PONG :"+last(m))
	case "PONG":
		c.pong(last(m))
	case "CAP":
		if len(m.Params) < 3 {
			return
		}
		switch sub := strings.ToUpper(m.Params[1]); sub {
		case "LS", "NEW":
			c.capLS(m, sub)
		case "ACK", "NAK", "DEL":
			c.capAck(m, sub)
		}
	case "AUTHENTICATE":
		if last(m) == "+" {
			c.authenticate()
		}
	case "900":
		if len(m.Params) >= 3 {
			c.loggedIn(m.Params[2])
		}
	case "901":
		c.loggedIn("")
	case "903", "907":
		c.saslDone("")
	case "902", "904", "905", "906", "908":
		c.saslDone(last(m))
	case "001":
		c.welcome(m)
	case "005":
		c.mu.Lock()
		for _, tok := range m.Params[1 : len(m.Params)-1] {
			c.is.apply(tok)
		}
		c.mu.Unlock()
	case "376", "422": // end of MOTD, or none
		c.afterMOTD()
	case "396": // our displayed host changed
		if len(m.Params) >= 2 {
			c.mu.Lock()
			c.me.host = m.Params[1]
			c.mu.Unlock()
		}
	case "432", "433", "436":
		c.nickTaken(m)
	case "731": // RPL_MONOFFLINE: the wanted nick is free
		c.wantNick()
	case "NICK":
		c.nickChange(m)
	case "JOIN":
		c.join(m)
	case "PART":
		c.part(m.Nick(), m.Params[0])
	case "KICK":
		c.kicked(m)
	case "QUIT":
		c.quit(m.Nick())
	case "MODE":
		c.mode(m)
	case "353":
		c.names(m)
	case "354":
		c.whox(m)
	case "352":
		c.who(m)
	case "330": // RPL_WHOISACCOUNT: me nick account :is logged in as
		if len(m.Params) >= 3 {
			c.whoisIdentified(m.Params[1], "330")
			c.setAccount(m.Params[1], m.Params[2])
		}
	case "307": // RPL_WHOISREGNICK: me nick :has identified for this nick
		c.whoisIdentified(m.Params[1], "307")
	case "318": // end of WHOIS
		if len(m.Params) >= 2 {
			if c.whoisIdentified(m.Params[1], "318") {
				c.setAccount(m.Params[1], m.Params[1])
			} else {
				c.finishLookup(m.Params[1])
			}
		}
	case "315": // end of WHO
		if len(m.Params) >= 2 {
			c.finishLookup(m.Params[1])
		}
	case "324": // RPL_CHANNELMODEIS: me #chan +modes args
		if len(m.Params) >= 3 {
			c.setModes(m.Params[1], m.Params[2])
		}
	case "332":
		if len(m.Params) >= 3 {
			c.setTopic(m.Params[1], m.Params[2])
		}
	case "TOPIC":
		if len(m.Params) >= 2 {
			c.setTopic(m.Params[0], m.Params[1])
		}
	case "403", "405", "471", "473", "474", "475", "477", "489":
		c.joinFailed(m)
	case "INVITE":
		c.invited(m)
	case "ACCOUNT":
		c.setAccount(m.Nick(), first(m))
	case "CHGHOST":
		if len(m.Params) >= 2 {
			c.chghost(m.Nick(), m.Params[0], m.Params[1])
		}
	case "BATCH":
		c.batch(m)
	case "ERROR":
		c.serverError(last(m))
	case "465", "466":
		c.serverError(last(m))
	case "PRIVMSG", "NOTICE":
		c.message(m)
	}
}

func first(m *ircmsg.Message) string {
	if len(m.Params) == 0 {
		return ""
	}
	return m.Params[0]
}

func last(m *ircmsg.Message) string {
	if len(m.Params) == 0 {
		return ""
	}
	return m.Params[len(m.Params)-1]
}

// pong measures the lag from a keep-alive PING's token.
func (c *Client) pong(token string) {
	ms, ok := strings.CutPrefix(token, "dockarr-")
	if !ok {
		return
	}
	var sent int64
	for _, ch := range ms {
		if ch < '0' || ch > '9' {
			return
		}
		sent = sent*10 + int64(ch-'0')
	}
	c.mu.Lock()
	c.st.Lag = time.Since(time.UnixMilli(sent))
	c.mu.Unlock()
}

// replayed reports whether a batch is history played back (a bouncer's
// buffer, CHATHISTORY), whose commands must not run again.
func (c *Client) replayed(ref string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.batches[ref]
	return t == "chathistory" || strings.HasSuffix(t, "playback") || strings.HasSuffix(t, "/chathistory")
}

func (c *Client) batch(m *ircmsg.Message) {
	if len(m.Params) == 0 {
		return
	}
	ref := m.Params[0]
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case strings.HasPrefix(ref, "+") && len(m.Params) >= 2:
		c.batches[ref[1:]] = strings.ToLower(m.Params[1])
	case strings.HasPrefix(ref, "-"):
		delete(c.batches, ref[1:])
	}
}

// serverError records why the server is closing the link, and whether it
// banned the bot.
func (c *Client) serverError(why string) {
	low := strings.ToLower(why)
	banned := false
	for _, w := range []string{"k-lined", "g-lined", "z-lined", "d-lined", "banned", "k:lined", "g:lined", "akill", "kline", "gline"} {
		banned = banned || strings.Contains(low, w)
	}
	c.mu.Lock()
	c.st.LastError = "server: " + why
	c.st.Banned = c.st.Banned || banned
	c.mu.Unlock()
	if banned {
		c.event(Event{Kind: EvBanned, Text: why})
	}
}

// message passes a PRIVMSG or NOTICE on, after answering CTCP and dropping
// what mustn't be acted on: the bot's own echoes, played-back history,
// and messages from before this connection.
func (c *Client) message(m *ircmsg.Message) {
	if len(m.Params) < 2 || m.Source == "" || !strings.Contains(m.Source, "!") {
		return // from a server
	}
	nick := m.Nick()
	c.mu.Lock()
	self := c.is.fold(nick) == c.is.fold(c.nick)
	since := c.since
	c.mu.Unlock()
	if self {
		return
	}
	if ok, t := m.GetTag("time"); ok {
		if at, err := time.Parse(time.RFC3339Nano, t); err == nil && at.Before(since.Add(-5*time.Second)) {
			return
		}
	}
	text := m.Params[1]
	notice := m.Command == "NOTICE"
	if strings.HasPrefix(text, "\x01") {
		if !notice {
			c.ctcp(nick, strings.Trim(text, "\x01"))
		}
		return
	}
	nuh, _ := m.NUH()
	msg := Msg{Nick: nick, Ident: nuh.User, Host: nuh.Host, Target: m.Params[0], Text: text, Notice: notice}
	_, msg.MsgID = m.GetTag("msgid")
	msg.Bot = m.HasTag("bot")
	c.mu.Lock()
	msg.Private = c.is.fold(msg.Target) == c.is.fold(c.nick)
	u := c.users[c.is.fold(nick)]
	if ok, acct := m.GetTag("account"); ok {
		msg.Account, msg.AccountKnown = acct, true
	} else if c.enabled["account-tag"] {
		msg.AccountKnown = true // no tag: not logged in
	} else if u != nil && u.account != "" {
		msg.Account, msg.AccountKnown = strings.TrimPrefix(u.account, "*"), true
	}
	if u != nil {
		u.ident, u.host = nuh.User, nuh.Host
	}
	c.mu.Unlock()
	if c.h.Message != nil {
		c.h.Message(msg)
	}
}
