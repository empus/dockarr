package irc

import (
	"bufio"
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeServer is the other end of a client's connection, driven by a test.
type fakeServer struct {
	t     *testing.T
	conn  net.Conn
	lines chan string
}

func newFake(t *testing.T) (*fakeServer, DialFunc) {
	f := &fakeServer{t: t, lines: make(chan string, 100)}
	var once sync.Once
	ready := make(chan struct{})
	return f, func(ctx context.Context, network, addr string) (net.Conn, error) {
		srv, cli := net.Pipe()
		once.Do(func() {
			f.conn = srv
			go func() {
				sc := bufio.NewScanner(srv)
				for sc.Scan() {
					f.lines <- sc.Text()
				}
				close(f.lines)
			}()
			close(ready)
		})
		<-ready
		return cli, nil
	}
}

// expect waits for a line from the client starting with prefix, skipping others.
func (f *fakeServer) expect(prefix string) string {
	f.t.Helper()
	timeout := time.After(3 * time.Second)
	for {
		select {
		case l, ok := <-f.lines:
			if !ok {
				f.t.Fatalf("connection closed waiting for %q", prefix)
			}
			if strings.HasPrefix(l, prefix) {
				return l
			}
		case <-timeout:
			f.t.Fatalf("timed out waiting for %q", prefix)
		}
	}
}

func (f *fakeServer) send(lines ...string) {
	f.t.Helper()
	for _, l := range lines {
		if _, err := f.conn.Write([]byte(l + "\r\n")); err != nil {
			f.t.Fatalf("write %q: %v", l, err)
		}
	}
}

// register takes the client through CAP, SASL PLAIN and the welcome.
func (f *fakeServer) register() {
	f.expect("CAP LS 302")
	f.expect("NICK dockarr")
	f.expect("USER dockarr 0 * :dockarr bot")
	f.send(":srv CAP * LS :account-tag account-notify extended-join multi-prefix sasl batch server-time")
	req := f.expect("CAP REQ")
	for _, want := range []string{"account-tag", "account-notify", "extended-join", "sasl", "batch"} {
		if !strings.Contains(req, want) {
			f.t.Fatalf("CAP REQ %q lacks %s", req, want)
		}
	}
	f.send(":srv CAP * ACK :" + strings.TrimPrefix(req, "CAP REQ :"))
	f.expect("AUTHENTICATE PLAIN")
	f.send("AUTHENTICATE +")
	f.expect("AUTHENTICATE ZG9ja2Fycg") // base64 of "dockarr\0dockarr\0…"
	f.send(":srv 900 dockarr dockarr!d@h dockarr :You are now logged in", ":srv 903 dockarr :SASL successful")
	f.expect("CAP END")
	f.send(":srv 001 dockarr :Welcome",
		":srv 005 dockarr NETWORK=Test PREFIX=(ov)@+ CHANMODES=b,k,l,imnpst EXTBAN=$,a WHOX BOT=B MONITOR :are supported",
		":srv 376 dockarr :End of MOTD")
}

func testConfig(dial DialFunc) Config {
	return Config{
		Servers: []Server{{Host: "irc.test", Port: 6667}}, Nick: "dockarr", AltNick: "dockarr2", Ident: "dockarr",
		Realname: "dockarr bot", SASL: SASL{Mech: "PLAIN", User: "dockarr", Password: "s3cret-pass"},
		OnConnect: []string{"MODE dockarr +x"}, Dial: dial, Quit: "bye", Version: "dockarr",
		Channels: []Channel{{Name: "#ops", Key: "k3y-value"}, {Name: "#media", InviteCmd: "PRIVMSG ChanServ :INVITE #media"}},
		Secrets:  []string{"s3cret-pass", "k3y-value"}, Flood: Flood{Burst: 50, Every: time.Millisecond},
	}
}

func TestRegisterJoinAndMessages(t *testing.T) {
	f, dial := newFake(t)
	msgs := make(chan Msg, 10)
	events := make(chan Event, 20)
	c := New(testConfig(dial), Handler{Message: func(m Msg) { msgs <- m }, Event: func(e Event) { events <- e }})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()

	f.register()
	f.expect("MODE dockarr +x")
	f.expect("MODE dockarr +B")
	f.expect("JOIN #ops k3y-value")
	f.expect("JOIN #media")
	f.send(":dockarr!dockarr@host.test JOIN #ops * :dockarr bot", ":srv 353 dockarr = #ops :@dockarr +Alice Bob")
	f.expect("WHO #ops %tnuhaf,152")
	f.send(":srv 354 dockarr 152 alice alice.host Alice H alice_acct", ":srv 354 dockarr 152 bob bob.host Bob H 0",
		":srv 315 dockarr #ops :End")
	f.send(":srv 473 dockarr #media :Cannot join channel (+i)")
	f.expect("PRIVMSG ChanServ :INVITE #media")

	// account-tag wins; then an untagged message means "not logged in".
	f.send("@account=alice_acct :Alice!alice@alice.host PRIVMSG #ops :!status",
		":Bob!bob@bob.host PRIVMSG dockarr :help")
	m := <-msgs
	if m.Account != "alice_acct" || !m.AccountKnown || m.Private || m.Text != "!status" {
		t.Fatalf("channel message = %+v", m)
	}
	m = <-msgs
	if m.Account != "" || !m.AccountKnown || !m.Private {
		t.Fatalf("private message = %+v", m)
	}

	// Played-back history is ignored.
	f.send(":srv BATCH +h1 chathistory #ops", "@batch=h1 :Alice!alice@alice.host PRIVMSG #ops :!restart sonarr",
		":srv BATCH -h1", "@account=alice_acct :Alice!alice@alice.host PRIVMSG #ops :after")
	if m = <-msgs; m.Text != "after" {
		t.Fatalf("history wasn't skipped: %+v", m)
	}

	// CTCP VERSION is answered by NOTICE.
	f.send(":Bob!bob@bob.host PRIVMSG dockarr :\x01VERSION\x01")
	f.expect("NOTICE Bob :\x01VERSION dockarr\x01")

	st := c.Status()
	if st.State != Connected || st.Account != "dockarr" || st.Network != "Test" || len(st.Channels) != 2 {
		t.Fatalf("status = %+v", st)
	}
	if !st.Channels[0].Joined || st.Channels[0].Modes != "@" || st.Channels[1].Why != "invite only (+i)" {
		t.Fatalf("channels = %+v", st.Channels)
	}
	if mask, _ := c.BanMask("Alice"); mask != "$a:alice_acct" {
		t.Fatalf("BanMask(Alice) = %q", mask)
	}
	if mask, _ := c.BanMask("Bob"); mask != "*!*@bob.host" {
		t.Fatalf("BanMask(Bob) = %q", mask)
	}
	if !c.IsOp("#ops") {
		t.Fatal("IsOp(#ops) = false")
	}
	f.send(":Alice!alice@alice.host MODE #ops -o+v dockarr dockarr")
	time.Sleep(50 * time.Millisecond)
	if c.IsOp("#ops") {
		t.Fatal("IsOp after -o = true")
	}

	for _, l := range c.RawLog() {
		if strings.Contains(l.Line, "s3cret-pass") || strings.Contains(l.Line, "k3y-value") || strings.Contains(l.Line, "ZG9ja2Fycg") {
			t.Fatalf("raw log shows a secret: %q", l.Line)
		}
	}

	cancel()
	f.expect("QUIT :bye")
	f.conn.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run didn't return after cancel")
	}
}

func TestNickInUseFallsBack(t *testing.T) {
	f, dial := newFake(t)
	cfg := testConfig(dial)
	cfg.SASL = SASL{}
	c := New(cfg, Handler{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)
	f.expect("CAP LS")
	f.send(":srv CAP * LS :multi-prefix")
	f.expect("CAP REQ :multi-prefix")
	f.send(":srv CAP * ACK :multi-prefix")
	f.expect("CAP END")
	f.send(":srv 433 * dockarr :Nickname is already in use")
	f.expect("NICK dockarr2")
	f.send(":srv 433 * dockarr2 :Nickname is already in use")
	f.expect("NICK dockarr_")
}

func TestSayRespectsBudget(t *testing.T) {
	c := New(Config{Nick: "dockarr", Ident: "d"}, Handler{})
	c.nick = "dockarr"
	c.Say("#chan", strings.Repeat("word ", 300), Reply, false)
	for {
		line, _ := c.q.next()
		if line == "" {
			break
		}
		// The server adds ":dockarr!~d@<63 chars> " before relaying it.
		if relayed := len(":dockarr!~d@") + 63 + 1 + len(line) + 2; relayed > 512 {
			t.Fatalf("relayed line is %d bytes", relayed)
		}
	}
}

func TestQueuePacing(t *testing.T) {
	q := newQueue(Flood{Burst: 2, Every: time.Second})
	now := time.Unix(0, 0)
	q.now = func() time.Time { return now }
	q.tokens, q.last = 2, now
	q.push(Alert, "#a", "PRIVMSG #a :one")
	q.push(Reply, "#a", "PRIVMSG #a :two")
	q.push(Control, "", "PONG :x")
	if l, _ := q.next(); l != "PONG :x" {
		t.Fatalf("control first, got %q", l)
	}
	if l, _ := q.next(); l != "PRIVMSG #a :two" {
		t.Fatalf("reply before alert, got %q", l)
	}
	if l, wait := q.next(); l != "" || wait <= 0 {
		t.Fatalf("bucket empty should wait, got %q %v", l, wait)
	}
	now = now.Add(2 * time.Second)
	if l, _ := q.next(); l != "PRIVMSG #a :one" {
		t.Fatalf("after refill got %q", l)
	}
	for range alertQueue + 5 {
		q.push(Alert, "#b", "x")
	}
	if d := q.takeDropped(); d["#b"] != 5 {
		t.Fatalf("dropped = %v", d)
	}
}

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		"PASS hunter2":                                  "PASS ****",
		"AUTHENTICATE ZG9ja2Fycg==":                     "AUTHENTICATE ****",
		"AUTHENTICATE PLAIN":                            "AUTHENTICATE PLAIN",
		"PRIVMSG NickServ :IDENTIFY bot hunter2":        "PRIVMSG NickServ :IDENTIFY ****",
		"PRIVMSG X@channels.undernet.org :login bot pw": "PRIVMSG X@channels.undernet.org :login ****",
		"JOIN #ops sekrit":                              "JOIN #ops ****",
	} {
		if got := redact(in, []string{"sekrit"}); got != want {
			t.Errorf("redact(%q) = %q, want %q", in, got, want)
		}
	}
}

// A line costs 2 seconds plus 1 per 120 bytes at the default pace, as
// ircu counts it.
func TestFloodCost(t *testing.T) {
	if got := cost(strings.Repeat("x", 240)) * DefaultFlood.Every.Seconds(); got != 4 {
		t.Fatalf("240 bytes cost %vs, want 4s", got)
	}
}

// Without account-notify, a looked-up account is asked for again once it's
// a minute old, since the server doesn't say when someone logs in.
func TestAccountAskedAgainWithoutNotify(t *testing.T) {
	f, dial := newFake(t)
	cfg := testConfig(dial)
	cfg.SASL, cfg.Channels, cfg.OnConnect = SASL{}, nil, nil
	c := New(cfg, Handler{Message: func(Msg) {}, Event: func(Event) {}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)
	f.expect("CAP LS 302")
	f.send(":srv CAP * LS :multi-prefix")
	f.expect("CAP REQ")
	f.send(":srv CAP * ACK :multi-prefix")
	f.expect("CAP END")
	f.send(":srv 001 dockarr :Welcome", ":srv 005 dockarr NETWORK=Test WHOX :are supported", ":srv 376 dockarr :End of MOTD")
	time.Sleep(100 * time.Millisecond)

	answer := func(account string) {
		f.expect("WHO alice %tnuhaf,152")
		f.send(":srv 354 dockarr 152 u alice.test alice H " + account)
	}
	go answer("0")
	if a, ok := c.LookupAccount(ctx, "alice"); !ok || a != "" {
		t.Fatalf("first lookup: %q %v", a, ok)
	}
	if a, ok := c.LookupAccount(ctx, "alice"); !ok || a != "" { // fresh: no WHO
		t.Fatalf("cached lookup: %q %v", a, ok)
	}
	c.mu.Lock()
	c.users[c.is.fold("alice")].checked = time.Now().Add(-2 * accountFresh)
	c.mu.Unlock()
	go answer("alice") // she logged in meanwhile
	if a, ok := c.LookupAccount(ctx, "alice"); !ok || a != "alice" {
		t.Fatalf("stale lookup: %q %v", a, ok)
	}
}
