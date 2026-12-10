package irc

import (
	"strings"
	"time"
)

// user is someone in a channel the bot shares, or who messaged it.
type user struct {
	nick, ident, host string
	// account is the services account: "" while unknown, "*" when the
	// user isn't logged in.
	account string
	// checked is when account was learnt. Without account-notify the
	// server doesn't say when it changes, so it's asked again after a while.
	checked time.Time
}

// channel is a configured channel and what the bot knows about it.
type channel struct {
	name   string
	joined bool
	why    string            // why the last join failed, while not joined
	users  map[string]string // folded nick → mode prefixes, e.g. "@+"
	topic  string
	modes  string    // modes without arguments, e.g. "cnt"
	retry  time.Time // when to try joining again
	tries  int       // failed joins in a row
}

// isupport is what the server's RPL_ISUPPORT (005) says.
type isupport struct {
	network   string
	casemap   string
	prefix    map[byte]byte // mode letter → prefix symbol, e.g. 'o' → '@'
	order     string        // prefix symbols, highest first
	chanmodes [4]string     // list, always-arg, arg-when-set, no-arg
	extban    string        // e.g. "$,a" or "~,a"
	bot       string        // the user mode marking a bot, e.g. "B"
	monitor   bool
	whox      bool
	nicklen   int
}

func defaultISupport() isupport {
	return isupport{casemap: "rfc1459", prefix: map[byte]byte{'o': '@', 'v': '+'}, order: "@+",
		chanmodes: [4]string{"b", "k", "l", "imnpst"}}
}

// apply reads one 005 token such as PREFIX=(ov)@+.
func (s *isupport) apply(tok string) {
	k, v, _ := strings.Cut(tok, "=")
	switch strings.ToUpper(k) {
	case "NETWORK":
		s.network = v
	case "CASEMAPPING":
		s.casemap = strings.ToLower(v)
	case "PREFIX":
		modes, syms, ok := strings.Cut(strings.TrimPrefix(v, "("), ")")
		if ok && len(modes) == len(syms) {
			s.prefix, s.order = map[byte]byte{}, syms
			for i := range len(modes) {
				s.prefix[modes[i]] = syms[i]
			}
		}
	case "CHANMODES":
		parts := strings.SplitN(v, ",", 4)
		for i := range parts {
			s.chanmodes[i] = parts[i]
		}
	case "EXTBAN":
		s.extban = v
	case "BOT":
		s.bot = v
	case "MONITOR":
		s.monitor = true
	case "WHOX":
		s.whox = true
	case "NICKLEN":
		n := 0
		for _, c := range v {
			if c < '0' || c > '9' {
				break
			}
			n = n*10 + int(c-'0')
		}
		s.nicklen = n
	}
}

// fold is the server's case-insensitive form of a nick or channel.
func (s *isupport) fold(name string) string {
	b := []byte(strings.ToLower(name))
	if s.casemap == "ascii" {
		return string(b)
	}
	for i, c := range b {
		switch c {
		case '[':
			b[i] = '{'
		case ']':
			b[i] = '}'
		case '\\':
			b[i] = '|'
		case '~':
			if s.casemap == "rfc1459" {
				b[i] = '^'
			}
		}
	}
	return string(b)
}

// modeArgs reports whether channel mode m takes an argument when set (adding)
// or unset.
func (s *isupport) modeArgs(m byte, adding bool) bool {
	if _, ok := s.prefix[m]; ok {
		return true
	}
	switch {
	case strings.IndexByte(s.chanmodes[0], m) >= 0, strings.IndexByte(s.chanmodes[1], m) >= 0:
		return true
	case strings.IndexByte(s.chanmodes[2], m) >= 0:
		return adding
	}
	return false
}

// AccountExtban is the extban that matches a services account, e.g.
// "$a:name" or "~a:name", or "" when the server has none.
func (s *isupport) accountExtban(account string) string {
	prefix, types, ok := strings.Cut(s.extban, ",")
	if !ok || !strings.Contains(types, "a") {
		return ""
	}
	if prefix == "" {
		prefix = "$"
	}
	return prefix + "a:" + account
}
