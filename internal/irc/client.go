// Package irc is a small IRCv3 client for dockarr's bots: it connects
// (directly or through a proxy, with TLS, certificate pinning and client
// certificates), negotiates capabilities, logs in with SASL, keeps its nick
// and channels, tracks who is logged in to which services account, and
// paces its output with a token bucket. It reconnects with backoff, rotating
// through the configured servers, and knows nothing about dockarr: the chat
// package gives it a Config and reacts to its Handler calls.
package irc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"slices"
	"strings"
	"sync"
	"time"
)

// Server is one server of a network.
type Server struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	TLS      bool   `json:"tls"`
	Password string `json:"-"` // PASS, e.g. for a bouncer
}

// Addr is host:port.
func (s Server) Addr() string { return net.JoinHostPort(s.Host, fmt.Sprint(s.Port)) }

// TLSOptions are how a TLS connection is checked and signed. Certificates
// are always verified, against the system's roots or, when Fingerprint is
// set, against that SHA-256 fingerprint of the server's certificate (for a
// self-signed server).
type TLSOptions struct {
	Fingerprint string
	CertPEM     string // client certificate, for CertFP and SASL EXTERNAL
	KeyPEM      string
}

// SASL is how the bot logs in to services while connecting.
type SASL struct {
	Mech     string // "PLAIN", "EXTERNAL", or "" for none
	User     string
	Password string
}

// Channel is a channel to stay in.
type Channel struct {
	Name string
	Key  string
	// InviteCmd and UnbanCmd are raw lines sent when the channel is invite
	// only (473) or the bot is banned (474), e.g. "PRIVMSG ChanServ :INVITE #x".
	InviteCmd, UnbanCmd string
}

// DialFunc opens a connection, e.g. through a proxy.
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// Config is everything a client needs. Lines in it (OnConnect, the channel
// commands) must already be single lines; the chat package checks them.
type Config struct {
	Servers  []Server
	Nick     string
	AltNick  string
	Ident    string
	Realname string
	TLS      TLSOptions
	SASL     SASL
	// OnConnect are raw lines sent once registered, before joining.
	OnConnect []string
	// RegainCmd is sent when the nick is taken, e.g.
	// "PRIVMSG NickServ :REGAIN nick password"; empty to just wait for it.
	RegainCmd string
	Channels  []Channel
	Flood     Flood
	Dial      DialFunc
	Route     string // how it connects, for the status: "direct", "gluetun"…
	Quit      string // QUIT message
	Version   string // CTCP VERSION reply
	// Secrets are values never shown in the raw log (passwords, keys).
	Secrets []string
}

// State is where a client is in its connection's life.
type State string

const (
	Stopped     State = "stopped"
	Connecting  State = "connecting"
	Registering State = "registering"
	Connected   State = "connected"
	Waiting     State = "waiting" // to reconnect
)

// Handler receives what happens. Both functions are called from the
// connection's reading goroutine, so they must not block.
type Handler struct {
	Message func(Msg)
	Event   func(Event)
}

// Msg is a PRIVMSG or NOTICE to a channel or to the bot.
type Msg struct {
	Nick, Ident, Host string
	// Account is the sender's services account, "" when not logged in.
	// AccountKnown is false when the client can't tell (use LookupAccount).
	Account      string
	AccountKnown bool
	Target       string // the channel, or the bot's nick
	Private      bool
	Notice       bool
	Text         string
	MsgID        string
	Bot          bool // sent by a bot (the IRCv3 bot tag); never answered
}

// EventKind is what an Event is about.
type EventKind string

const (
	EvConnected    EventKind = "connected"    // registered with the server
	EvDisconnected EventKind = "disconnected" // Err says why
	EvJoined       EventKind = "joined"       // the bot joined Channel
	EvJoinFailed   EventKind = "join-failed"  // Text says why
	EvKicked       EventKind = "kicked"
	EvUserJoined   EventKind = "user-joined" // Nick joined Channel
	EvAccount      EventKind = "account"     // Nick logged in to Account ("" when out)
	EvBanned       EventKind = "banned"      // the server banned the bot (K-line and so on)
	EvSASLFailed   EventKind = "sasl-failed"
)

// Event is a change the chat package may act on.
type Event struct {
	Kind    EventKind
	Channel string
	Nick    string
	Account string
	Text    string
	Err     error
}

// Client is one connection to one network.
type Client struct {
	h   Handler
	q   *queue
	raw *rawLog

	mu      sync.Mutex
	cfg     Config
	st      status
	conn    net.Conn
	wmu     sync.Mutex // serialises writes to conn
	nick    string     // current nick
	me      user       // the bot's own ident and host, as others see them
	is      isupport
	caps    map[string]string // capabilities offered, and their values
	enabled map[string]bool   // capabilities in use
	users   map[string]*user  // folded nick → user
	chans   map[string]*channel
	batches map[string]string // open batch reference → type
	since   time.Time         // when this connection opened
	lookups map[string][]chan string
	// identified is a WHOIS in progress: true when the server said the nick
	// is identified (307) but named no account (330). On networks where
	// nicks are the accounts, the nick is then the account.
	identified map[string]bool
	sts        map[string]stsPolicy
	ctcpLast   map[string]time.Time
	kick       chan string // a reconnect request: "" for the next server, or a host
	pinged     time.Time   // when the last keep-alive PING went out
	nickTried  time.Time   // when the wanted nick was last asked for
}

// New returns a client; start it with Run.
func New(cfg Config, h Handler) *Client {
	if cfg.Flood.Every == 0 {
		cfg.Flood = DefaultFlood
	}
	c := &Client{h: h, cfg: cfg, q: newQueue(cfg.Flood), raw: newRawLog(rawKept), kick: make(chan string, 1),
		sts: map[string]stsPolicy{}, ctcpLast: map[string]time.Time{}}
	c.raw.setSecrets(cfg.Secrets)
	c.st.State = Stopped
	c.reset()
	return c
}

// reset forgets the connection's state. Call with mu held (or before Run).
func (c *Client) reset() {
	c.is = defaultISupport()
	c.caps, c.enabled = map[string]string{}, map[string]bool{}
	c.users, c.batches, c.lookups = map[string]*user{}, map[string]string{}, map[string][]chan string{}
	c.identified = map[string]bool{}
	c.me = user{ident: c.cfg.Ident}
	c.chans = map[string]*channel{}
	for _, ch := range c.cfg.Channels {
		c.chans[c.is.fold(ch.Name)] = &channel{name: ch.Name, users: map[string]string{}}
	}
}

// Run connects and stays connected until ctx ends, then quits.
func (c *Client) Run(ctx context.Context) {
	idx, fails := 0, 0
	for {
		c.mu.Lock()
		servers := slices.Clone(c.cfg.Servers)
		c.mu.Unlock()
		if len(servers) == 0 {
			c.setState(Stopped, errors.New("no servers set up"))
			<-ctx.Done()
			return
		}
		idx %= len(servers)
		registered, err := c.safeSession(ctx, servers[idx])
		if err != nil && ctx.Err() == nil {
			c.raw.note("disconnected: " + err.Error())
		}
		c.event(Event{Kind: EvDisconnected, Err: err})
		if ctx.Err() != nil {
			c.setState(Stopped, nil)
			return
		}
		if registered > 5*time.Minute {
			fails = 0
		}
		fails++
		delay := backoff(fails)
		c.mu.Lock()
		banned := c.st.Banned
		c.mu.Unlock()
		if banned {
			delay = min(30*time.Minute<<min(fails-1, 3), 6*time.Hour)
		}
		next := idx + 1
		select {
		case host := <-c.kick:
			delay, next = 0, pickServer(servers, host, idx+1)
		default:
		}
		idx = next
		c.wait(delay, err)
		select {
		case <-ctx.Done():
			c.setState(Stopped, nil)
			return
		case host := <-c.kick:
			idx = pickServer(servers, host, idx)
		case <-time.After(delay):
		}
	}
}

// backoff is how long to wait before the nth reconnect in a row: 5s, 10s,
// 20s… up to 5 minutes, with up to a fifth more at random.
func backoff(n int) time.Duration {
	d := min(5*time.Second<<min(n-1, 6), 5*time.Minute)
	return d + time.Duration(rand.Int64N(int64(d/5)+1))
}

// pickServer is the index of the server named host ("host" or "host:port"),
// or def when host is empty or unknown.
func pickServer(servers []Server, host string, def int) int {
	for i, s := range servers {
		if host != "" && (strings.EqualFold(s.Host, host) || strings.EqualFold(s.Addr(), host)) {
			return i
		}
	}
	return def % len(servers)
}

// safeSession runs one connection, turning a panic into an error so one bad
// line can't take dockarr down. It returns how long it was registered.
func (c *Client) safeSession(ctx context.Context, s Server) (registered time.Duration, err error) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("irc: connection crashed", "server", s.Host, "panic", r)
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	return c.session(ctx, s)
}

// Jump reconnects, to the server named host or else to the next one.
func (c *Client) Jump(host string) error {
	c.mu.Lock()
	servers := c.cfg.Servers
	c.mu.Unlock()
	if host != "" && pickServer(servers, host, -1) < 0 {
		return fmt.Errorf("%s isn't one of this bot's servers", host)
	}
	select {
	case c.kick <- host:
	default:
	}
	c.closeConn("Jumping to another server")
	return nil
}

// Reconnect reconnects to the same server.
func (c *Client) Reconnect() {
	c.mu.Lock()
	host := c.st.Server
	c.mu.Unlock()
	select {
	case c.kick <- host:
	default:
	}
	c.closeConn("Reconnecting")
}

// closeConn quits and closes the current connection, if any.
func (c *Client) closeConn(reason string) {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return
	}
	c.writeNow("QUIT :" + reason)
	time.AfterFunc(2*time.Second, func() { conn.Close() })
}

func (c *Client) event(e Event) {
	if c.h.Event != nil {
		c.h.Event(e)
	}
}
