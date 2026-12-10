package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/irc"
	t "github.com/empus/dockarr/internal/irctext"
)

// Reply limits: lines one reply may send, and list items per page.
const (
	channelLines = 5
	privateLines = 15
	channelPage  = 5
	privatePage  = 10
	pageTTL      = 5 * time.Minute
)

// call is one command being run.
type call struct {
	ctx     context.Context
	b       *bot
	client  *irc.Client
	msg     irc.Msg
	user    *BotUser // nil for someone who isn't a bot user
	role    Role
	cmd     *Command
	args    []string
	rest    string         // the arguments as typed
	channel string         // the channel it was sent in, "" in private
	chcfg   *ChannelConfig // that channel's settings
	cfg     BotConfig

	head  []string // always shown
	items []string // paged
	noun  string   // what items are, for the footer: "downloads"
	hint  string   // after the footer, e.g. "narrow with find"
}

// say adds lines to the reply.
func (c *call) say(lines ...string) { c.head = append(c.head, lines...) }

// list sets the reply's paged items.
func (c *call) list(noun, hint string, items []string) {
	c.items, c.noun, c.hint = items, noun, hint
}

// errorf is a failure shown to the user.
type userError struct{ msg string }

func (e *userError) Error() string { return e.msg }

func errorf(format string, a ...any) error { return &userError{fmt.Sprintf(format, a...)} }

// page is the rest of a long reply, for "more".
type page struct {
	items   []string
	shown   int // items already sent
	noun    string
	hint    string
	expires time.Time
}

func pageKey(target, nick string) string { return strings.ToLower(target + "\x00" + nick) }

// style is how a target shows formatting.
func (c *call) style(private bool) t.Style {
	if private {
		return t.Style{Format: true, Emoji: true}
	}
	return chanStyle(c.client, c.chcfg, c.channel)
}

// chanStyle is how a channel shows formatting: as set, with "auto" turning
// it off where the channel blocks colour (+c).
func chanStyle(client *irc.Client, ch *ChannelConfig, name string) t.Style {
	if ch == nil {
		return t.Style{Format: true, Emoji: true}
	}
	st := t.Style{Format: ch.Format != "off", Emoji: ch.Emoji}
	if ch.Format == "auto" && client.NoColour(name) {
		st.Format = false
	}
	return st
}

// send delivers the reply: in the channel (addressed to the caller) or in
// private, within the line limits, keeping the rest for "more". In a
// channel set to send long replies privately, a long one goes there.
func (c *call) send() {
	if len(c.head) == 0 && len(c.items) == 0 {
		return
	}
	private := c.channel == ""
	if !private && c.chcfg != nil && c.chcfg.LongToPM && len(c.head)+len(c.items) > channelLines {
		c.client.Say(c.channel, c.msg.Nick+": "+t.Info+" sent you the details privately.", irc.Reply, false)
		private = true
	}
	target := c.msg.Nick
	if !private {
		target = c.channel
	}
	maxLines, pageSize := privateLines, privatePage
	if !private {
		maxLines, pageSize = channelLines, channelPage
	}
	pageSize = max(1, min(pageSize, maxLines-len(c.head)-1))
	lines := c.head
	if len(c.items) > 0 {
		pg := &page{items: c.items, noun: c.noun, hint: c.hint}
		lines = append(lines, c.b.nextPage(pg, pageSize)...)
		if pg.shown < len(pg.items) {
			pg.expires = time.Now().Add(pageTTL)
			c.b.mu.Lock()
			c.b.pages[pageKey(target, c.msg.Nick)] = pg
			c.b.mu.Unlock()
		}
	}
	if len(lines) > maxLines {
		rest := lines[maxLines-1:]
		lines = append(lines[:maxLines-1:maxLines-1], t.C(t.Grey, fmt.Sprintf("… %d more lines: more", len(rest))))
		c.b.mu.Lock()
		c.b.pages[pageKey(target, c.msg.Nick)] = &page{items: rest, expires: time.Now().Add(pageTTL)}
		c.b.mu.Unlock()
	}
	st := c.style(private)
	for i, l := range lines {
		if !private && i == 0 {
			l = c.msg.Nick + ": " + l
		}
		c.client.Say(target, t.Render(l, st), irc.Reply, false)
	}
}

// nextPage takes the next items from pg, with a footer when more are left.
func (b *bot) nextPage(pg *page, size int) []string {
	from := pg.shown
	to := min(from+size, len(pg.items))
	out := append([]string{}, pg.items[from:to]...)
	pg.shown = to
	if to < len(pg.items) || from > 0 {
		var foot string
		if pg.noun != "" {
			foot = fmt.Sprintf("showing %d–%d of %d %s", from+1, to, len(pg.items), pg.noun)
		} else {
			foot = fmt.Sprintf("%d of %d", to, len(pg.items))
		}
		if to < len(pg.items) {
			foot = t.Join(foot, "more", pg.hint)
		}
		out = append(out, t.C(t.Grey, foot))
	}
	return out
}

// confirm is an action waiting for its caller to say "yes".
type confirm struct {
	what    string
	run     func(ctx context.Context) error
	expires time.Time
	target  string // where the question was asked
}

// ask holds an action until the caller confirms it within 30 seconds.
func (c *call) ask(question string, run func(ctx context.Context) error) {
	target := c.channel
	if target == "" {
		target = c.msg.Nick
	}
	c.b.mu.Lock()
	c.b.pending[strings.ToLower(c.msg.Nick)] = &confirm{what: question, run: run, expires: time.Now().Add(30 * time.Second), target: target}
	c.b.mu.Unlock()
	c.say(t.Warn + " " + question + " Reply " + t.B("yes") + " within 30 seconds to go ahead.")
}

// limiter is a token bucket for incoming commands.
type limiter struct {
	tokens float64
	last   time.Time
	rate   float64 // tokens per second
	burst  float64
	warned bool // told to slow down since their last command ran
}

func (l *limiter) allow(now time.Time) bool {
	if l.last.IsZero() {
		l.tokens = l.burst
	} else {
		l.tokens = min(l.burst, l.tokens+now.Sub(l.last).Seconds()*l.rate)
	}
	l.last = now
	if l.tokens < 1 {
		return false
	}
	l.tokens--
	return true
}
