package irc

import (
	"strings"
	"time"
)

// ctcp answers CTCP queries (VERSION, PING, TIME, CLIENTINFO), at most one
// per nick every 5 seconds and five a minute in all, so it can't be used to
// flood the bot off the network.
func (c *Client) ctcp(nick, body string) {
	verb, arg, _ := strings.Cut(body, " ")
	verb = strings.ToUpper(verb)
	if verb == "ACTION" {
		return
	}
	now := time.Now()
	c.mu.Lock()
	f := c.is.fold(nick)
	if now.Sub(c.ctcpLast[f]) < 5*time.Second || c.ctcpBudget(now) {
		c.mu.Unlock()
		return
	}
	c.ctcpLast[f] = now
	version := c.cfg.Version
	c.mu.Unlock()
	var reply string
	switch verb {
	case "VERSION":
		reply = "VERSION " + version
	case "PING":
		reply = "PING " + arg
	case "TIME":
		reply = "TIME " + now.Format(time.RFC1123)
	case "CLIENTINFO":
		reply = "CLIENTINFO ACTION CLIENTINFO PING TIME VERSION"
	default:
		return
	}
	c.send(Reply, nick, "NOTICE "+nick+" :\x01"+reply+"\x01")
}

// ctcpBudget reports whether five CTCP replies already went out in the last
// minute, and forgets older ones. Call with mu held.
func (c *Client) ctcpBudget(now time.Time) bool {
	n := 0
	for k, t := range c.ctcpLast {
		if now.Sub(t) > time.Minute {
			delete(c.ctcpLast, k)
		} else {
			n++
		}
	}
	return n >= 5
}
