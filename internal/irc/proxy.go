package irc

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

// HTTPProxy dials through an HTTP proxy with CONNECT, such as gluetun's.
// settle is a pause after the proxy accepts the tunnel and before the
// connection is used: gluetun up to v3.41.3 can lose the first bytes a
// client sends straight after CONNECT (the start of a TLS handshake).
func HTTPProxy(proxyAddr, user, pass string, settle time.Duration) DialFunc {
	return HTTPProxyVia(func(ctx context.Context) (net.Conn, error) {
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", proxyAddr)
		if err != nil {
			return nil, fmt.Errorf("proxy %s: %w", proxyAddr, unwrapOp(err))
		}
		return conn, nil
	}, user, pass, settle)
}

// HTTPProxyVia is HTTPProxy over a connection to the proxy that open makes,
// e.g. through docker exec when the proxy's port can't be reached directly.
func HTTPProxyVia(open func(ctx context.Context) (net.Conn, error), user, pass string, settle time.Duration) DialFunc {
	return func(ctx context.Context, _, addr string) (net.Conn, error) {
		conn, err := open(ctx)
		if err != nil {
			return nil, err
		}
		if dl, ok := ctx.Deadline(); ok {
			conn.SetDeadline(dl)
		}
		req := "CONNECT " + addr + " HTTP/1.1\r\nHost: " + addr + "\r\n"
		if user != "" {
			req += "Proxy-Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass)) + "\r\n"
		}
		if _, err := io.WriteString(conn, req+"\r\n"); err != nil {
			conn.Close()
			return nil, fmt.Errorf("proxy: %w", err)
		}
		br := bufio.NewReader(conn)
		resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
		if err != nil {
			conn.Close()
			return nil, fmt.Errorf("proxy: %w", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			conn.Close()
			return nil, fmt.Errorf("proxy refused the connection: %s", resp.Status)
		}
		select {
		case <-time.After(settle):
		case <-ctx.Done():
			conn.Close()
			return nil, ctx.Err()
		}
		conn.SetDeadline(time.Time{})
		if br.Buffered() > 0 { // the server spoke first; keep what it said
			return bufConn{conn, br}, nil
		}
		return conn, nil
	}
}

// bufConn reads what was already buffered before the connection itself.
type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (b bufConn) Read(p []byte) (int, error) { return b.r.Read(p) }

// SOCKS5Proxy dials through a SOCKS5 proxy (RFC 1928), with a username and
// password (RFC 1929) when user is set. The proxy resolves the host name.
func SOCKS5Proxy(proxyAddr, user, pass string) DialFunc {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		port, _ := strconv.Atoi(portStr)
		if len(host) > 255 || len(user) > 255 || len(pass) > 255 {
			return nil, errors.New("socks5: host, user or password too long")
		}
		var d net.Dialer
		conn, err := d.DialContext(ctx, network, proxyAddr)
		if err != nil {
			return nil, fmt.Errorf("proxy %s: %w", proxyAddr, unwrapOp(err))
		}
		if dl, ok := ctx.Deadline(); ok {
			conn.SetDeadline(dl)
		}
		if err := socksHandshake(conn, host, port, user, pass); err != nil {
			conn.Close()
			return nil, fmt.Errorf("socks5: %w", err)
		}
		conn.SetDeadline(time.Time{})
		return conn, nil
	}
}

func socksHandshake(conn net.Conn, host string, port int, user, pass string) error {
	method := byte(0x00)
	if user != "" {
		method = 0x02
	}
	if _, err := conn.Write([]byte{5, 1, method}); err != nil {
		return err
	}
	var reply [2]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return err
	}
	if reply[0] != 5 || reply[1] != method {
		return errors.New("the proxy doesn't accept this login method")
	}
	if method == 0x02 {
		msg := append([]byte{1, byte(len(user))}, user...)
		msg = append(append(msg, byte(len(pass))), pass...)
		if _, err := conn.Write(msg); err != nil {
			return err
		}
		if _, err := io.ReadFull(conn, reply[:]); err != nil {
			return err
		}
		if reply[1] != 0 {
			return errors.New("the proxy refused the username or password")
		}
	}
	req := append([]byte{5, 1, 0, 3, byte(len(host))}, host...)
	req = binary.BigEndian.AppendUint16(req, uint16(port))
	if _, err := conn.Write(req); err != nil {
		return err
	}
	var head [4]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		return err
	}
	if head[1] != 0 {
		return fmt.Errorf("the proxy couldn't connect (code %d)", head[1])
	}
	skip := map[byte]int{1: 4, 4: 16}[head[3]]
	if head[3] == 3 {
		var n [1]byte
		if _, err := io.ReadFull(conn, n[:]); err != nil {
			return err
		}
		skip = int(n[0])
	}
	_, err := io.ReadFull(conn, make([]byte, skip+2))
	return err
}
