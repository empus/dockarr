// Package irctext formats text for IRC: bold and colour codes, emoji status
// prefixes, aligned tables, progress bars, sizes and durations, and splitting
// long text into lines that fit the protocol's 512-byte limit without
// breaking a character or losing the formatting.
//
// Text from outside (titles, nicks, app errors) goes through Clean before it
// is formatted, so it can't add lines to the stream or change formatting.
package irctext

import "strings"

// IRC formatting control codes.
const (
	Bold      = "\x02"
	colour    = "\x03"
	Italic    = "\x1d"
	Underline = "\x1f"
	Reset     = "\x0f"
)

// Colours that read on both dark and light client themes.
const (
	Green  = "03"
	Red    = "04"
	Orange = "07"
	Grey   = "14"
)

// Status emoji, kept to the start of a line.
const (
	OK       = "✅"
	Warn     = "⚠️"
	Problem  = "❌"
	Repaired = "🔧"
	Update   = "⬆️"
	Download = "📥"
	TV       = "📺"
	Movie    = "🎬"
	Storage  = "💾"
	Link     = "🔌"
	Health   = "🩺"
	Status   = "📊"
	Request  = "🎟️"
	Wait     = "⏳"
	Info     = "ℹ️"
	Search   = "🔎"
	User     = "👤"
	Unknown  = "❓"
	Calendar = "📅"
	New      = "🆕"
	Play     = "▶️"
	Shield   = "🛡️"
)

var emoji = []string{OK, Warn, Problem, Repaired, Update, Download, TV, Movie, Storage, Link, Health, Status,
	Request, Wait, Info, Search, User, Unknown, Calendar, New, Play, Shield}

// B makes s bold.
func B(s string) string { return Bold + s + Bold }

// C colours s with one of the colour constants. A leading digit in s is
// protected, so "C(Green, "5 ok")" can't turn into colour 035.
func C(c, s string) string { return colour + c + Bold + Bold + s + colour }

// Style is how a target shows formatting.
type Style struct {
	Format bool // bold and colour codes (off in a +c channel)
	Emoji  bool
}

// Render applies st to text built with this package: it removes the
// formatting codes or the status emoji the target doesn't want.
func Render(text string, st Style) string {
	if !st.Format {
		text = Strip(text)
	}
	if !st.Emoji {
		for _, e := range emoji {
			text = strings.ReplaceAll(text, e+" ", "")
			text = strings.ReplaceAll(text, e, "")
		}
	}
	return text
}

// Strip removes every formatting code, colours included.
func Strip(s string) string {
	if !strings.ContainsAny(s, "\x02\x03\x04\x0f\x11\x16\x1d\x1e\x1f") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case 0x02, 0x0f, 0x11, 0x16, 0x1d, 0x1e, 0x1f:
		case 0x03:
			i = skipColour(s, i)
		case 0x04:
			i = skipHexColour(s, i)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// skipColour returns the index of the last byte of the colour code at i.
func skipColour(s string, i int) int {
	n := digits(s, i+1, 2)
	i += n
	if n > 0 && i+1 < len(s) && s[i+1] == ',' {
		if m := digits(s, i+2, 2); m > 0 {
			i += 1 + m
		}
	}
	return i
}

// skipHexColour returns the index of the last byte of the hex colour code
// at i: up to 6 hex digits, optionally a comma and 6 more.
func skipHexColour(s string, i int) int {
	i += hexRun(s, i+1, 6)
	if i+1 < len(s) && s[i+1] == ',' && hexRun(s, i+2, 6) == 6 {
		i += 7
	}
	return i
}

func digits(s string, from, most int) int {
	n := 0
	for n < most && from+n < len(s) && s[from+n] >= '0' && s[from+n] <= '9' {
		n++
	}
	return n
}

func hexRun(s string, from, most int) int {
	n := 0
	for n < most && from+n < len(s) && strings.IndexByte("0123456789abcdefABCDEF", s[from+n]) >= 0 {
		n++
	}
	return n
}

// Clean makes text from outside safe to send: line breaks and other control
// characters become spaces (so it can't add IRC commands), formatting codes
// are removed, runs of spaces collapse and it's cut to at most max runes
// (0 for no limit).
func Clean(s string, max int) string {
	s = Strip(s)
	var b strings.Builder
	space := false
	n := 0
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == '\u2028' || r == '\u2029' {
			r = ' '
		}
		if r == ' ' {
			if space || b.Len() == 0 {
				continue
			}
			space = true
		} else {
			space = false
		}
		if max > 0 && n == max {
			out := strings.TrimRight(b.String(), " ")
			return out + "…"
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimRight(b.String(), " ")
}
