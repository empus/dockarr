package irc

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func listen(t *testing.T, serve func(net.Conn)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go serve(c)
		}
	}()
	return l.Addr().String()
}

func TestHTTPProxy(t *testing.T) {
	addr := listen(t, func(c net.Conn) {
		defer c.Close()
		req, err := http.ReadRequest(bufio.NewReader(c))
		if err != nil || req.Method != http.MethodConnect || req.Host != "irc.test:6697" ||
			req.Header.Get("Proxy-Authorization") != "Basic ZG9ja2Fycjpwdw==" {
			io.WriteString(c, "HTTP/1.1 407 Proxy Authentication Required\r\n\r\n")
			return
		}
		io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n")
		io.WriteString(c, "hello\n")
	})
	conn, err := HTTPProxy(addr, "dockarr", "pw", 10*time.Millisecond)(context.Background(), "tcp", "irc.test:6697")
	if err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(conn).ReadString('\n')
	if line != "hello\n" {
		t.Fatalf("through the tunnel: %q", line)
	}
	if _, err := HTTPProxy(addr, "dockarr", "wrong", 0)(context.Background(), "tcp", "irc.test:6697"); err == nil ||
		!strings.Contains(err.Error(), "407") {
		t.Fatalf("bad password err = %v", err)
	}
}

func TestSOCKS5Proxy(t *testing.T) {
	addr := listen(t, func(c net.Conn) {
		defer c.Close()
		buf := make([]byte, 512)
		io.ReadFull(c, buf[:3]) // 5 1 2
		c.Write([]byte{5, 2})
		io.ReadFull(c, buf[:2]) // 1 ulen
		u := make([]byte, buf[1])
		io.ReadFull(c, u)
		io.ReadFull(c, buf[:1])
		p := make([]byte, buf[0])
		io.ReadFull(c, p)
		if string(u) != "u" || string(p) != "p" {
			c.Write([]byte{1, 1})
			return
		}
		c.Write([]byte{1, 0})
		io.ReadFull(c, buf[:5]) // 5 1 0 3 len
		host := make([]byte, buf[4]+2)
		io.ReadFull(c, host)
		if string(host[:len(host)-2]) != "irc.test" {
			c.Write([]byte{5, 4, 0, 1, 0, 0, 0, 0, 0, 0})
			return
		}
		c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0x1a, 0x0b})
		io.WriteString(c, "hi\n")
	})
	conn, err := SOCKS5Proxy(addr, "u", "p")(context.Background(), "tcp", "irc.test:6697")
	if err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(conn).ReadString('\n')
	if line != "hi\n" {
		t.Fatalf("through the proxy: %q", line)
	}
	if _, err := SOCKS5Proxy(addr, "u", "x")(context.Background(), "tcp", "irc.test:6697"); err == nil {
		t.Fatal("wrong password accepted")
	}
}
