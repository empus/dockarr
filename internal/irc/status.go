package irc

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/irctext"
)

// status is what Status reports; guarded by Client.mu.
type status struct {
	State      State
	Server     string // host:port
	TLS        bool
	Route      string
	Nick       string
	WantNick   string
	Account    string // what the bot is logged in to services as
	Network    string
	Lag        time.Duration
	Since      time.Time // when the current state began
	Registered time.Time // zero until registered
	RetryAt    time.Time // while waiting
	LastError  string
	Banned     bool // the server banned the bot
	SASLError  string
	Sent, Recv int
	joinedOnce bool // the channels were joined on this connection
}

// Status is a client's live state.
type Status struct {
	State       State           `json:"state" enum:"stopped,connecting,registering,connected,waiting"`
	Server      string          `json:"server,omitempty"`
	TLS         bool            `json:"tls"`
	Route       string          `json:"route,omitempty"`
	Nick        string          `json:"nick,omitempty"`
	WantNick    string          `json:"wantNick,omitempty"`
	Account     string          `json:"account,omitempty" doc:"Services account the bot is logged in as"`
	Network     string          `json:"network,omitempty"`
	LagMS       int64           `json:"lagMs"`
	Since       time.Time       `json:"since"`
	RetryAt     *time.Time      `json:"retryAt,omitempty"`
	LastError   string          `json:"lastError,omitempty"`
	Banned      bool            `json:"banned"`
	SASLError   string          `json:"saslError,omitempty"`
	Caps        []string        `json:"caps"`
	MissingCaps []string        `json:"missingCaps" doc:"Capabilities dockarr wants that the server didn't give"`
	Channels    []ChannelStatus `json:"channels"`
	Queue       int             `json:"queue" doc:"Lines waiting to be sent"`
	Sent        int             `json:"sent"`
	Received    int             `json:"received"`
}

// ChannelStatus is one configured channel.
type ChannelStatus struct {
	Name   string `json:"name"`
	Joined bool   `json:"joined"`
	Why    string `json:"why,omitempty" doc:"Why the bot isn't in it"`
	Modes  string `json:"modes,omitempty" doc:"The bot's own prefixes, e.g. @"`
	Users  int    `json:"users"`
	Topic  string `json:"topic,omitempty"`
}

// Status returns the client's live state.
func (c *Client) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.st
	out := Status{State: s.State, Server: s.Server, TLS: s.TLS, Route: s.Route, Nick: c.nick, WantNick: c.cfg.Nick,
		Account: s.Account, Network: c.is.network, LagMS: s.Lag.Milliseconds(), Since: s.Since, LastError: s.LastError,
		Banned: s.Banned, SASLError: s.SASLError, Queue: c.q.depth(), Sent: s.Sent, Received: s.Recv,
		Caps: []string{}, MissingCaps: []string{}, Channels: []ChannelStatus{}}
	if s.State == Waiting && !s.RetryAt.IsZero() {
		t := s.RetryAt
		out.RetryAt = &t
	}
	if s.State != Connected && s.State != Registering {
		out.Nick = ""
	}
	if s.State == Connected {
		for cp := range c.enabled {
			out.Caps = append(out.Caps, cp)
		}
		for _, cp := range wantedCaps {
			if !c.enabled[cp] {
				out.MissingCaps = append(out.MissingCaps, cp)
			}
		}
		slices.Sort(out.Caps)
	}
	me := c.is.fold(c.nick)
	for _, cfg := range c.cfg.Channels {
		ch := c.chans[c.is.fold(cfg.Name)]
		if ch == nil {
			continue
		}
		cs := ChannelStatus{Name: cfg.Name, Joined: ch.joined, Why: ch.why, Users: len(ch.users), Topic: ch.topic}
		if ch.joined {
			cs.Modes = ch.users[me]
		} else if cs.Why == "" && s.State == Connected {
			cs.Why = "joining"
		}
		out.Channels = append(out.Channels, cs)
	}
	return out
}

func (c *Client) setState(s State, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.st.State, c.st.Since = s, time.Now()
	if err != nil {
		c.st.LastError = err.Error()
	}
}

// wait records that the client waits d before reconnecting, after err.
func (c *Client) wait(d time.Duration, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.st.State, c.st.Since, c.st.RetryAt = Waiting, time.Now(), time.Now().Add(d)
	if err != nil {
		c.st.LastError = err.Error()
	}
	c.raw.note(fmt.Sprintf("trying again in %s", d.Round(time.Second)))
	for _, ch := range c.chans {
		ch.joined = false
	}
}

const rawKept = 500

// RawLine is one line sent or received, or a note of what the connection did.
type RawLine struct {
	Time time.Time `json:"time"`
	Out  bool      `json:"out" doc:"Sent by the bot"`
	Note bool      `json:"note,omitempty" doc:"dockarr's own note (connecting, a failure), not an IRC line"`
	Line string    `json:"line"`
}

// rawLog keeps the last lines, with secrets hidden.
type rawLog struct {
	mu      sync.Mutex
	lines   []RawLine
	next    int
	full    bool
	secrets []string
}

func newRawLog(n int) *rawLog { return &rawLog{lines: make([]RawLine, n)} }

func (r *rawLog) setSecrets(s []string) {
	r.mu.Lock()
	r.secrets = slices.DeleteFunc(slices.Clone(s), func(v string) bool { return len(v) < 3 })
	r.mu.Unlock()
}

func (r *rawLog) add(out bool, line string) { r.put(RawLine{Out: out, Line: line}) }

// note records what the connection did, between the IRC lines.
func (r *rawLog) note(line string) { r.put(RawLine{Note: true, Line: line}) }

func (r *rawLog) put(l RawLine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	l.Time, l.Line = time.Now(), irctext.Strip(redact(l.Line, r.secrets))
	r.lines[r.next] = l
	r.next = (r.next + 1) % len(r.lines)
	r.full = r.full || r.next == 0
}

// redact hides passwords and keys in a line: SASL payloads, PASS, services
// logins and any configured secret wherever it appears.
func redact(line string, secrets []string) string {
	cmd := line
	if strings.HasPrefix(cmd, "@") {
		_, cmd, _ = strings.Cut(cmd, " ")
	}
	upper := strings.ToUpper(cmd)
	switch {
	case strings.HasPrefix(upper, "AUTHENTICATE ") && !strings.HasPrefix(upper, "AUTHENTICATE PLAIN") &&
		!strings.HasPrefix(upper, "AUTHENTICATE EXTERNAL") && upper != "AUTHENTICATE +":
		return "AUTHENTICATE ****"
	case strings.HasPrefix(upper, "PASS "):
		return "PASS ****"
	}
	for _, word := range []string{"IDENTIFY ", "LOGIN ", "GHOST ", "REGAIN ", "RECOVER ", "AUTH "} {
		if i := strings.Index(upper, " :"+word); i >= 0 && strings.HasPrefix(upper, "PRIVMSG ") {
			return line[:len(line)-len(cmd)] + cmd[:i+2+len(word)] + "****"
		}
	}
	for _, s := range secrets {
		line = strings.ReplaceAll(line, s, "****")
	}
	return line
}

// RawLog returns the last lines sent and received, oldest first.
func (c *Client) RawLog() []RawLine {
	r := c.raw
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.full {
		return slices.Clone(r.lines[:r.next])
	}
	return append(slices.Clone(r.lines[r.next:]), r.lines[:r.next]...)
}

// stsPolicy is a network's Strict Transport Security policy: use TLS on
// port until the policy expires.
type stsPolicy struct {
	port  int
	until time.Time
}

func (c *Client) stsFor(host string) (stsPolicy, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.sts[strings.ToLower(host)]
	return p, ok && time.Now().Before(p.until) && p.port > 0
}
