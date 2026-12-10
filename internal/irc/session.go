package irc

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/ergochat/irc-go/ircmsg"
)

const (
	pingAfter    = 90 * time.Second  // send a PING after this long without a line
	deadAfter    = 180 * time.Second // give up after this long without one
	registerTime = 60 * time.Second
	maxLine      = 8191 + 512 // tags plus the message
)

// session runs one connection until it drops, and returns how long it was
// registered and why it ended.
func (c *Client) session(ctx context.Context, srv Server) (time.Duration, error) {
	c.mu.Lock()
	c.reset()
	c.st = status{State: Connecting, Server: srv.Addr(), TLS: srv.TLS, Route: c.cfg.Route, WantNick: c.cfg.Nick, Since: time.Now()}
	cfg := c.cfg
	c.mu.Unlock()
	c.q.clear()

	via := ""
	if cfg.Route != "" && cfg.Route != "direct" {
		via = " through " + cfg.Route
	}
	c.raw.note(fmt.Sprintf("connecting to %s%s", srv.Addr(), via))
	conn, secure, err := c.dial(ctx, cfg, srv)
	if err != nil {
		return 0, err
	}
	c.raw.note("connected; registering")
	c.mu.Lock()
	c.conn, c.since = conn, time.Now()
	c.st.State, c.st.TLS = Registering, secure
	c.mu.Unlock()
	defer func() {
		conn.Close()
		c.mu.Lock()
		c.conn = nil
		for _, waiting := range c.lookups {
			for _, ch := range waiting {
				close(ch)
			}
		}
		c.lookups = map[string][]chan string{}
		c.mu.Unlock()
	}()

	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go c.writer(sctx, conn)
	go func() {
		<-sctx.Done()
		if ctx.Err() != nil { // dockarr is stopping, or the bot was turned off
			c.mu.Lock()
			quit := c.cfg.Quit
			c.mu.Unlock()
			c.writeNow("QUIT :" + quit)
			time.AfterFunc(2*time.Second, func() { conn.Close() })
		}
	}()

	c.send(Control, "", "CAP LS 302")
	if srv.Password != "" {
		c.send(Control, "", "PASS "+srv.Password)
	}
	c.send(Control, "", "NICK "+cfg.Nick)
	c.send(Control, "", fmt.Sprintf("USER %s 0 * :%s", cfg.Ident, cfg.Realname))
	c.mu.Lock()
	c.nick = cfg.Nick
	c.mu.Unlock()

	err = c.read(sctx, conn)
	c.mu.Lock()
	var registered time.Duration
	if !c.st.Registered.IsZero() {
		registered = time.Since(c.st.Registered)
	}
	c.mu.Unlock()
	return registered, err
}

// dial connects to srv, upgrading to TLS when srv asks for it or the
// network's STS policy requires it.
func (c *Client) dial(ctx context.Context, cfg Config, srv Server) (net.Conn, bool, error) {
	addr, secure := srv.Addr(), srv.TLS
	if p, ok := c.stsFor(srv.Host); ok && !secure {
		addr, secure = net.JoinHostPort(srv.Host, fmt.Sprint(p.port)), true
	}
	dial := cfg.Dial
	if dial == nil {
		d := &net.Dialer{Timeout: 20 * time.Second, KeepAlive: 30 * time.Second}
		dial = d.DialContext
	}
	dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, err := dial(dctx, "tcp", addr)
	if err != nil {
		return nil, false, fmt.Errorf("connect to %s: %w", addr, unwrapOp(err))
	}
	if !secure {
		return conn, false, nil
	}
	tc, err := tlsConfig(cfg.TLS, srv.Host)
	if err != nil {
		conn.Close()
		return nil, false, err
	}
	t := tls.Client(conn, tc)
	if err := t.HandshakeContext(dctx); err != nil {
		conn.Close()
		return nil, false, fmt.Errorf("TLS with %s: %w", addr, unwrapOp(err))
	}
	return t, true, nil
}

// tlsConfig verifies the server against the system's roots, or only against
// the pinned fingerprint when one is set, and presents the client
// certificate when there is one.
func tlsConfig(o TLSOptions, host string) (*tls.Config, error) {
	tc := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if pin := NormalizeFingerprint(o.Fingerprint); pin != "" {
		tc.InsecureSkipVerify = true // checked against the pin instead, below
		tc.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("the server sent no certificate")
			}
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if got := hex.EncodeToString(sum[:]); got != pin {
				return fmt.Errorf("the server's certificate fingerprint is %s, not the pinned one", got)
			}
			return nil
		}
	}
	if o.CertPEM != "" {
		cert, err := tls.X509KeyPair([]byte(o.CertPEM), []byte(o.KeyPEM))
		if err != nil {
			return nil, fmt.Errorf("client certificate: %w", err)
		}
		tc.Certificates = []tls.Certificate{cert}
	}
	return tc, nil
}

// NormalizeFingerprint lowercases a SHA-256 fingerprint and removes colons
// and spaces; it returns "" for anything that isn't one.
func NormalizeFingerprint(fp string) string {
	fp = strings.ToLower(strings.NewReplacer(":", "", " ", "").Replace(fp))
	if b, err := hex.DecodeString(fp); err != nil || len(b) != sha256.Size {
		return ""
	}
	return fp
}

// CertFingerprint is the SHA-256 fingerprint of a PEM certificate, as
// services show it for CertFP.
func CertFingerprint(certPEM, keyPEM string) (string, error) {
	cert, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(cert.Certificate[0])
	return hex.EncodeToString(sum[:]), nil
}

func unwrapOp(err error) error {
	var op *net.OpError
	if errors.As(err, &op) && op.Err != nil {
		return op.Err
	}
	return err
}

// read handles lines until the connection drops, sending keep-alive PINGs
// and giving up when the server goes quiet or registration takes too long.
func (c *Client) read(ctx context.Context, conn net.Conn) error {
	lines := make(chan string)
	errc := make(chan error, 1)
	go func() {
		r := bufio.NewReaderSize(conn, 4096)
		for {
			line, err := readLine(r)
			if err != nil {
				errc <- err
				return
			}
			select {
			case lines <- line:
			case <-ctx.Done():
				return
			}
		}
	}()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	heard := time.Now()
	for {
		select {
		case <-ctx.Done():
			// Wait briefly for the server's goodbye after our QUIT.
			select {
			case err := <-errc:
				return quitErr(err)
			case <-time.After(3 * time.Second):
				return context.Canceled
			}
		case err := <-errc:
			c.mu.Lock()
			why := c.st.LastError
			c.mu.Unlock()
			if why != "" && (errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed)) {
				return errors.New(why)
			}
			return quitErr(err)
		case line := <-lines:
			heard = time.Now()
			c.raw.add(false, line)
			m, err := ircmsg.ParseLine(line)
			if err != nil {
				continue
			}
			c.handle(&m)
		case now := <-tick.C:
			c.mu.Lock()
			state, since, pinged := c.st.State, c.since, c.pinged
			c.mu.Unlock()
			switch {
			case state == Registering && now.Sub(since) > registerTime:
				return errors.New("the server didn't finish registering us within a minute")
			case now.Sub(heard) > deadAfter:
				return fmt.Errorf("no reply from the server for %s", deadAfter)
			case c.retryNick(now):
			case now.Sub(heard) > pingAfter && now.Sub(pinged) > pingAfter:
				c.mu.Lock()
				c.pinged = now
				c.mu.Unlock()
				c.send(Control, "", fmt.Sprintf("PING :dockarr-%d", now.UnixMilli()))
			}
		}
	}
}

func quitErr(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return errors.New("the server closed the connection")
	}
	return err
}

// readLine reads one line without its CRLF, cutting overlong ones.
func readLine(r *bufio.Reader) (string, error) {
	var b []byte
	for {
		part, more, err := r.ReadLine()
		if err != nil {
			return "", err
		}
		if len(b) < maxLine {
			b = append(b, part...)
		}
		if !more {
			break
		}
	}
	return string(b[:min(len(b), maxLine)]), nil
}

// writer sends queued lines as the token bucket allows.
func (c *Client) writer(ctx context.Context, conn net.Conn) {
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		line, wait := c.q.next()
		if line != "" {
			if c.write(conn, line) != nil {
				conn.Close()
				return
			}
			continue
		}
		if wait == 0 {
			wait = time.Hour
		}
		timer.Reset(wait)
		select {
		case <-ctx.Done():
			return
		case <-c.q.wake:
		case <-timer.C:
		}
	}
}

func (c *Client) write(conn net.Conn, line string) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
	_, err := io.WriteString(conn, line+"\r\n")
	if err == nil {
		c.raw.add(true, line)
		c.mu.Lock()
		c.st.Sent++
		c.mu.Unlock()
	}
	return err
}

// writeNow sends a line straight away, ahead of the queue (QUIT).
func (c *Client) writeNow(line string) {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn != nil {
		c.write(conn, line)
	}
}

// send queues one line; CR, LF and NUL become spaces, so it stays one line.
func (c *Client) send(p Priority, target, line string) {
	line = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == 0 {
			return ' '
		}
		return r
	}, line)
	c.q.push(p, target, line)
}
