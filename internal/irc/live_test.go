package irc

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLiveServer runs the client against a real IRC server: `make irc-dev`
// starts one (ergo) and `make irc-test` runs this with DOCKARR_IRC_TEST set
// to its plain-text address.
func TestLiveServer(t *testing.T) {
	addr := os.Getenv("DOCKARR_IRC_TEST")
	if addr == "" {
		t.Skip("DOCKARR_IRC_TEST isn't set (make irc-test)")
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	var p int
	fmt.Sscan(port, &p)
	suffix := fmt.Sprint(time.Now().UnixNano() % 100000)
	bot, alice := "dkbot"+suffix, "alice"+suffix

	msgs := make(chan Msg, 10)
	joined := make(chan string, 4)
	c := New(Config{Servers: []Server{{Host: host, Port: p}}, Nick: bot, Ident: "dockarr", Realname: "dockarr test",
		Channels: []Channel{{Name: "#dockarr-test"}}, Flood: Flood{Burst: 20, Every: 100 * time.Millisecond}, Quit: "bye"},
		Handler{Message: func(m Msg) { msgs <- m }, Event: func(e Event) {
			if e.Kind == EvJoined {
				joined <- e.Channel
			}
		}})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	select {
	case <-joined:
	case <-time.After(15 * time.Second):
		t.Fatalf("didn't join: %+v", c.Status())
	}

	// A person registers an account, joins and talks to the bot.
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	rd := bufio.NewReader(conn)
	send := func(l string) { fmt.Fprintf(conn, "%s\r\n", l) }
	wait := func(substr string) {
		t.Helper()
		conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		for {
			l, err := rd.ReadString('\n')
			if err != nil {
				t.Fatalf("waiting for %q: %v", substr, err)
			}
			if strings.HasPrefix(l, "PING") {
				send("PONG" + strings.TrimPrefix(strings.TrimSpace(l), "PING"))
			}
			if strings.Contains(l, substr) {
				return
			}
		}
	}
	send("NICK " + alice)
	send("USER alice 0 * :Alice")
	wait(" 001 ")
	send("PRIVMSG NickServ :REGISTER s3cret-test-pass")
	wait("registered")
	send("JOIN #dockarr-test")
	wait("366")
	send("PRIVMSG #dockarr-test :!status")
	select {
	case m := <-msgs:
		if !strings.EqualFold(m.Account, alice) || !m.AccountKnown || m.Text != "!status" {
			t.Fatalf("message = %+v", m)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the bot didn't see the message")
	}
	if acct, ok := c.LookupAccount(ctx, alice); !ok || !strings.EqualFold(acct, alice) {
		t.Fatalf("LookupAccount = %q, %v", acct, ok)
	}

	st := c.Status()
	if st.State != Connected || len(st.Channels) != 1 || !st.Channels[0].Joined || st.Channels[0].Users < 2 {
		t.Fatalf("status = %+v", st)
	}
	for _, cp := range []string{"account-notify", "account-tag", "extended-join"} {
		for _, m := range st.MissingCaps {
			if m == cp {
				t.Errorf("ergo offers %s, but the client didn't take it", cp)
			}
		}
	}

	c.Say("#dockarr-test", strings.Repeat("word ", 200), Reply, false)
	wait("PRIVMSG #dockarr-test :word")
}
