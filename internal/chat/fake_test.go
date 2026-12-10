package chat

import (
	"bufio"
	"context"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/downloads"
	"github.com/empus/dockarr/internal/requests"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/store/sqlite"
)

// fakeSeerr records requests.
type fakeSeerr struct {
	mu       sync.Mutex
	made     []requests.NewRequest
	asUser   []int
	requests []requests.Request
}

func (f *fakeSeerr) Users(context.Context) ([]requests.SeerrUser, error) {
	return []requests.SeerrUser{{ID: 7, DisplayName: "Alice"}, {ID: 8, DisplayName: "Bob"}}, nil
}

func (f *fakeSeerr) Search(_ context.Context, q string) ([]requests.Result, error) {
	all := []requests.Result{
		{TmdbID: 1, Type: "tv", Title: "Severance", Year: "2022"},
		{TmdbID: 2, Type: "movie", Title: "Dune", Year: "2021", Status: requests.StatusAvailable, Plex: "https://plex.test/dune"},
		{TmdbID: 3, Type: "movie", Title: "Dune", Year: "1984"},
	}
	var out []requests.Result
	for _, r := range all {
		if strings.Contains(strings.ToLower(r.Title), strings.ToLower(q)) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeSeerr) Show(context.Context, int) (requests.Show, error) {
	return requests.Show{TmdbID: 1, TvdbID: 11, Title: "Severance", Year: "2022", Seasons: []requests.Season{
		{Number: 1, Episodes: 9, Status: requests.StatusAvailable}, {Number: 2, Episodes: 10}, {Number: 3, Episodes: 10}}}, nil
}

func (f *fakeSeerr) MovieStatus(context.Context, int) (requests.Result, error) {
	return requests.Result{}, nil
}

func (f *fakeSeerr) Request(_ context.Context, as int, r requests.NewRequest) (requests.Created, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.made, f.asUser = append(f.made, r), append(f.asUser, as)
	return requests.Created{ID: 42, Status: "pending"}, nil
}

func (f *fakeSeerr) Find(context.Context, requests.Query) ([]requests.Request, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests, nil
}

func (f *fakeSeerr) Decide(context.Context, int, bool) error { return nil }
func (f *fakeSeerr) PublicURL(context.Context) string        { return "https://seerr.test" }
func (f *fakeSeerr) set(r []requests.Request)                { f.mu.Lock(); f.requests = r; f.mu.Unlock() }
func (f *fakeSeerr) last() (requests.NewRequest, int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.made) == 0 {
		return requests.NewRequest{}, 0, false
	}
	return f.made[len(f.made)-1], f.asUser[len(f.asUser)-1], true
}

type fakeDownloads struct{ snap downloads.Snapshot }

func (f *fakeDownloads) Snapshot(context.Context) downloads.Snapshot { return f.snap }
func (f *fakeDownloads) Recent(context.Context, int) ([]downloads.Finished, error) {
	return nil, nil
}
func (f *fakeDownloads) Upcoming(context.Context, int) ([]downloads.Episode, error) {
	return nil, nil
}

type fakeSystem struct {
	mu        sync.Mutex
	restarted []string
	proxyErr  error // why Gluetun's proxy can't be used
}

func (f *fakeSystem) Health(context.Context) ([]AppHealth, error) {
	return []AppHealth{{ID: "sonarr", Name: "Sonarr", State: "running", Health: "healthy"},
		{ID: "radarr", Name: "Radarr", State: "running", Health: "unhealthy", Problem: "can't reach qBittorrent"}}, nil
}
func (f *fakeSystem) Storage(context.Context) (setup.Storage, error) { return setup.Storage{}, nil }
func (f *fakeSystem) VPN(context.Context) setup.VPNStatus {
	return setup.VPNStatus{Container: "running", Tunnel: "up", Port: 51413}
}
func (f *fakeSystem) Restart(_ context.Context, app string) error {
	f.mu.Lock()
	f.restarted = append(f.restarted, app)
	f.mu.Unlock()
	return nil
}
func (f *fakeSystem) Recheck(context.Context) bool                        { return true }
func (f *fakeSystem) Streams(context.Context) ([]Stream, error)           { return nil, nil }
func (f *fakeSystem) RecentlyAdded(context.Context, int) ([]Added, error) { return nil, nil }
func (f *fakeSystem) GluetunProxy(context.Context) (func(context.Context) (net.Conn, error), string, string, error) {
	return nil, "", "", f.proxyErr
}
func (f *fakeSystem) Location(context.Context) *time.Location { return time.UTC }

// ircd is the server end of a bot's connection.
type ircd struct {
	t     *testing.T
	mu    sync.Mutex
	conn  net.Conn
	lines chan string
	ready chan struct{}
}

func (s *ircd) dial(context.Context, string, string) (net.Conn, error) {
	srv, cli := net.Pipe()
	s.mu.Lock()
	s.conn = srv
	s.mu.Unlock()
	go func() {
		sc := bufio.NewScanner(srv)
		for sc.Scan() {
			s.lines <- sc.Text()
		}
	}()
	close(s.ready)
	return cli, nil
}

func (s *ircd) send(lines ...string) {
	s.t.Helper()
	for _, l := range lines {
		if _, err := s.conn.Write([]byte(l + "\r\n")); err != nil {
			s.t.Fatalf("write %q: %v", l, err)
		}
	}
}

// expect waits for a line starting with prefix, skipping others.
func (s *ircd) expect(prefix string) string {
	s.t.Helper()
	timeout := time.After(8 * time.Second)
	for {
		select {
		case l := <-s.lines:
			if strings.HasPrefix(l, prefix) {
				return l
			}
		case <-timeout:
			s.t.Fatalf("timed out waiting for %q", prefix)
		}
	}
}

// replies collects the PRIVMSG/NOTICE text sent to target until quiet.
func (s *ircd) replies(target string) []string {
	s.t.Helper()
	var out []string
	quiet := time.After(3 * time.Second)
	for {
		select {
		case l := <-s.lines:
			for _, cmd := range []string{"PRIVMSG ", "NOTICE "} {
				if p := cmd + target + " :"; strings.HasPrefix(l, p) {
					out = append(out, strings.TrimPrefix(l, p))
					quiet = time.After(400 * time.Millisecond)
				}
			}
		case <-quiet:
			return out
		}
	}
}

// harness runs a manager with one bot in #media, connected to a fake
// server, with alice (account alice) as an admin linked to Seerr user 7.
type harness struct {
	m      *Manager
	srv    *ircd
	seerr  *fakeSeerr
	sys    *fakeSystem
	dl     *fakeDownloads
	botID  int64
	cancel context.CancelFunc
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	dir := t.TempDir()
	st, err := sqlite.Open(ctx, filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	box, err := secrets.Open(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{srv: &ircd{t: t, lines: make(chan string, 500), ready: make(chan struct{})},
		seerr: &fakeSeerr{}, sys: &fakeSystem{}, dl: &fakeDownloads{}, cancel: cancel}
	h.m = New(Deps{Store: st, Box: box, Version: "1.2.3", Downloads: h.dl, Seerr: h.seerr, System: h.sys})
	h.m.dial = h.srv.dial
	done := make(chan struct{})
	go func() { h.m.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; st.Close() })

	cfg := DefaultConfig()
	cfg.Servers = []ServerConfig{{Host: "irc.test", Port: 6667}}
	cfg.FloodBurst, cfg.FloodEvery = 50, 0.01
	cfg.Channels = []ChannelConfig{{Name: "#media", Alerts: []string{CatApps, CatImports}, Commands: "all", Format: "off", Emoji: false}}
	for i := 0; i < 100; i++ {
		h.m.mu.Lock()
		running := h.m.ctx != nil
		h.m.mu.Unlock()
		if running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	v, err := h.m.Create(ctx, "test", true, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	h.botID = v.ID
	if _, err := h.m.CreateUser(ctx, v.ID, "alice", UserData{Accounts: []string{"alice"}, Role: "admin", SeerrID: 7}); err != nil {
		t.Fatal(err)
	}
	<-h.srv.ready
	s := h.srv
	s.expect("CAP LS 302")
	s.send(":srv CAP * LS :account-tag account-notify extended-join multi-prefix message-tags")
	req := s.expect("CAP REQ")
	s.send(":srv CAP * ACK :" + strings.TrimPrefix(req, "CAP REQ :"))
	s.expect("CAP END")
	s.send(":srv 001 dockarr :Welcome",
		":srv 005 dockarr NETWORK=Test PREFIX=(ov)@+ CHANMODES=b,k,l,imnpst EXTBAN=$,a WHOX :are supported",
		":srv 376 dockarr :End of MOTD")
	s.expect("JOIN #media")
	s.send(":dockarr!dockarr@bot.test JOIN #media * :dockarr bot",
		":srv 353 dockarr = #media :@dockarr alice bob",
		":srv 366 dockarr #media :End of NAMES")
	time.Sleep(200 * time.Millisecond)
	return h
}

// waitAccount waits until the bot knows who's logged in as account.
func (h *harness) waitAccount(account string) {
	h.m.mu.Lock()
	b := h.m.bots[h.botID]
	h.m.mu.Unlock()
	for i := 0; i < 200; i++ {
		if c := b.irc(); c != nil {
			if _, ok := c.NickOfAccount(account); ok {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.srv.t.Fatalf("the bot never learnt who %s is", account)
}

// say sends a channel message from nick, logged in as account ("" for none).
func (h *harness) say(nick, account, text string) {
	tag := ""
	if account != "" {
		tag = "@account=" + account + " "
	}
	h.srv.send(tag + ":" + nick + "!u@" + nick + ".test PRIVMSG #media :" + text)
}
