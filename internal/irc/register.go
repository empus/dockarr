package irc

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ergochat/irc-go/ircmsg"
	"github.com/ergochat/irc-go/ircutils"
)

// wantedCaps are the IRCv3 capabilities the client asks for when offered.
var wantedCaps = []string{
	"account-notify", "account-tag", "away-notify", "batch", "cap-notify", "chghost", "echo-message",
	"extended-join", "invite-notify", "labeled-response", "message-tags", "multi-prefix", "server-time",
	"setname", "standard-replies", "userhost-in-names",
}

// capLS handles CAP LS and CAP NEW: it records what's offered, applies an
// STS policy, and asks for what the client wants.
func (c *Client) capLS(m *ircmsg.Message, sub string) {
	last := m.Params[len(m.Params)-1]
	more := len(m.Params) >= 4 && m.Params[2] == "*"
	c.mu.Lock()
	for _, tok := range strings.Fields(last) {
		k, v, _ := strings.Cut(tok, "=")
		c.caps[k] = v
	}
	stsValue, hasSTS := c.caps["sts"]
	secure := c.st.TLS
	host, _, _ := strings.Cut(c.st.Server, ":")
	c.mu.Unlock()
	if hasSTS && c.applySTS(host, stsValue, secure) {
		return // reconnecting with TLS
	}
	if more {
		return
	}
	var req []string
	c.mu.Lock()
	for _, cp := range wantedCaps {
		if _, ok := c.caps[cp]; ok && !c.enabled[cp] {
			req = append(req, cp)
		}
	}
	if c.cfg.SASL.Mech != "" && sub == "LS" {
		if _, ok := c.caps["sasl"]; ok {
			req = append(req, "sasl")
		}
	}
	registering := c.st.State == Registering
	c.mu.Unlock()
	if len(req) > 0 {
		c.send(Control, "", "CAP REQ :"+strings.Join(req, " "))
	} else if registering && sub == "LS" {
		c.send(Control, "", "CAP END")
	}
}

// applySTS records or applies a Strict Transport Security policy. Over a
// plain connection it reconnects with TLS on the policy's port.
func (c *Client) applySTS(host, value string, secure bool) bool {
	var port, duration int
	for _, kv := range strings.Split(value, ",") {
		k, v, _ := strings.Cut(kv, "=")
		n, _ := strconv.Atoi(v)
		switch k {
		case "port":
			port = n
		case "duration":
			duration = n
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	key := strings.ToLower(host)
	if !secure {
		if port == 0 {
			return false
		}
		// Upgrade now; the policy's duration comes over the secure connection.
		c.sts[key] = stsPolicy{port: port, until: time.Now().Add(time.Minute)}
		c.st.LastError = fmt.Sprintf("the network requires TLS (STS): reconnecting on port %d", port)
		if c.conn != nil {
			go c.conn.Close()
		}
		select {
		case c.kick <- host:
		default:
		}
		return true
	}
	if duration == 0 {
		delete(c.sts, key)
		return false
	}
	p := c.sts[key]
	if p.port == 0 {
		p.port = portOf(c.st.Server)
	}
	p.until = time.Now().Add(time.Duration(duration) * time.Second)
	c.sts[key] = p
	return false
}

func portOf(addr string) int {
	_, p, _ := strings.Cut(addr, ":")
	n, _ := strconv.Atoi(p)
	return n
}

// capAck handles CAP ACK, NAK and DEL.
func (c *Client) capAck(m *ircmsg.Message, sub string) {
	list := strings.Fields(m.Params[len(m.Params)-1])
	c.mu.Lock()
	sasl := false
	for _, cp := range list {
		name := strings.TrimPrefix(cp, "-")
		switch {
		case sub == "ACK" && !strings.HasPrefix(cp, "-"):
			c.enabled[name] = true
			sasl = sasl || name == "sasl"
		default:
			delete(c.enabled, name)
		}
	}
	mech := c.cfg.SASL.Mech
	registering := c.st.State == Registering
	c.mu.Unlock()
	switch {
	case sasl && mech != "":
		c.send(Control, "", "AUTHENTICATE "+mech)
	case registering && (sub == "ACK" || sub == "NAK"):
		c.send(Control, "", "CAP END")
	}
}

// authenticate answers the server's AUTHENTICATE + with the credentials.
func (c *Client) authenticate() {
	c.mu.Lock()
	s := c.cfg.SASL
	c.mu.Unlock()
	if s.Mech == "EXTERNAL" {
		c.send(Control, "", "AUTHENTICATE +")
		return
	}
	raw := []byte(s.User + "\x00" + s.User + "\x00" + s.Password)
	for _, part := range ircutils.EncodeSASLResponse(raw) {
		c.send(Control, "", "AUTHENTICATE "+part)
	}
}

// saslDone ends SASL, successfully or not, and finishes registering.
func (c *Client) saslDone(failed string) {
	c.mu.Lock()
	c.st.SASLError = failed
	c.mu.Unlock()
	if failed != "" {
		c.event(Event{Kind: EvSASLFailed, Text: failed})
	}
	c.send(Control, "", "CAP END")
}

// welcome handles RPL_WELCOME: the bot is registered.
func (c *Client) welcome(m *ircmsg.Message) {
	c.mu.Lock()
	c.nick = m.Params[0]
	c.st.State, c.st.Registered, c.st.Since, c.st.RetryAt, c.st.LastError = Connected, time.Now(), time.Now(), time.Time{}, ""
	c.st.Banned = false
	cfg := c.cfg
	c.mu.Unlock()
	c.event(Event{Kind: EvConnected})
	for _, line := range cfg.OnConnect {
		c.send(Control, "", line)
	}
}

// afterMOTD runs once the server has described itself (after 005s,
// at the end of the MOTD): mark the bot as a bot, watch for the wanted
// nick, and join the channels.
func (c *Client) afterMOTD() {
	c.mu.Lock()
	if c.st.Registered.IsZero() || c.st.joinedOnce {
		c.mu.Unlock()
		return
	}
	c.st.joinedOnce = true
	bot, nick, want, monitor := c.is.bot, c.nick, c.cfg.Nick, c.is.monitor
	regain := c.cfg.RegainCmd
	c.mu.Unlock()
	if bot != "" {
		c.send(Control, "", fmt.Sprintf("MODE %s +%s", nick, bot))
	}
	if !strings.EqualFold(nick, want) {
		if monitor {
			c.send(Control, "", "MONITOR + "+want)
		}
		if regain != "" {
			c.send(Control, "", regain)
		}
	}
	c.joinAll()
}

// nickTaken handles 432/433/436 while registering: try the alternative
// nick, then the nick with a suffix.
func (c *Client) nickTaken(m *ircmsg.Message) {
	c.mu.Lock()
	registering := c.st.Registered.IsZero()
	tried := c.nick
	alt := c.cfg.AltNick
	want := c.cfg.Nick
	c.mu.Unlock()
	if !registering {
		return
	}
	next := alt
	if next == "" || strings.EqualFold(tried, alt) {
		next = want + "_"
		if strings.HasSuffix(tried, "_") {
			next = tried + "_"
		}
	}
	if len(next) > 30 {
		next = want[:min(len(want), 20)] + strconv.Itoa(int(time.Now().UnixNano()%1000))
	}
	c.mu.Lock()
	c.nick = next
	c.mu.Unlock()
	c.send(Control, "", "NICK "+next)
}

// wantNick tries for the configured nick again: when MONITOR says it's
// free, or every minute without MONITOR.
func (c *Client) wantNick() {
	c.mu.Lock()
	nick, want, ok := c.nick, c.cfg.Nick, c.st.State == Connected
	c.mu.Unlock()
	if ok && !strings.EqualFold(nick, want) {
		c.send(Control, "", "NICK "+want)
	}
}

// retryNick tries for the configured nick once a minute on servers without
// MONITOR. It reports whether it sent anything.
func (c *Client) retryNick(now time.Time) bool {
	c.mu.Lock()
	due := c.st.State == Connected && !c.is.monitor && !strings.EqualFold(c.nick, c.cfg.Nick) && now.Sub(c.nickTried) > time.Minute
	if due {
		c.nickTried = now
	}
	c.mu.Unlock()
	if due {
		c.wantNick()
	}
	return due
}

// loggedIn records the account from RPL_LOGGEDIN (900) or logout (901).
func (c *Client) loggedIn(account string) {
	c.mu.Lock()
	c.st.Account = account
	c.mu.Unlock()
}
