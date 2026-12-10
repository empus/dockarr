package irctext

import (
	"strings"
	"unicode/utf8"
)

// Split breaks text into lines of at most budget bytes each: at line breaks,
// then at the last space that fits (or between characters in a long word),
// never inside a UTF-8 character or a formatting code. Formatting still open
// at a break is opened again on the next line.
func Split(text string, budget int) []string {
	budget = max(budget, 32)
	var out []string
	for _, para := range strings.Split(text, "\n") {
		out = append(out, splitLine(para, budget)...)
	}
	return out
}

func splitLine(s string, budget int) []string {
	var out []string
	var st state
	prefix := ""
	for {
		room := budget - len(prefix)
		if len(s) <= room {
			return append(out, prefix+s)
		}
		cut := breakAt(s, room)
		out = append(out, prefix+strings.TrimRight(s[:cut], " "))
		st.scan(s[:cut])
		s = strings.TrimLeft(s[cut:], " ")
		if s == "" {
			return out
		}
		prefix = st.prefix()
	}
}

// breakAt is where to cut s so the first part is at most room bytes: after
// the last space in the second half of that, or else at the last whole
// character or code.
func breakAt(s string, room int) int {
	last, space := 0, 0
	for i := 0; i < len(s); {
		n := codeLen(s, i)
		if n == 0 {
			_, n = utf8.DecodeRuneInString(s[i:])
		}
		if i+n > room {
			break
		}
		if s[i] == ' ' {
			space = i
		}
		i += n
		last = i
	}
	if space > room/2 {
		return space
	}
	return max(last, 1)
}

// state is the formatting open at a point in a line.
type state struct {
	bold, italic, underline bool
	fg, bg                  string
}

func (st *state) scan(s string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case 0x02:
			st.bold = !st.bold
		case 0x1d:
			st.italic = !st.italic
		case 0x1f:
			st.underline = !st.underline
		case 0x0f:
			*st = state{}
		case 0x03:
			end := skipColour(s, i)
			code := s[i+1 : end+1]
			if code == "" {
				st.fg, st.bg = "", ""
			} else {
				fg, bg, _ := strings.Cut(code, ",")
				st.fg = fg
				if bg != "" {
					st.bg = bg
				}
			}
			i = end
		}
	}
}

// prefix opens the formatting again at the start of a line.
func (st state) prefix() string {
	var b strings.Builder
	if st.fg != "" {
		b.WriteString(colour + st.fg)
		if st.bg != "" {
			b.WriteString("," + st.bg)
		}
		b.WriteString(Bold + Bold) // so a digit after it isn't read as part of the colour
	}
	if st.bold {
		b.WriteString(Bold)
	}
	if st.italic {
		b.WriteString(Italic)
	}
	if st.underline {
		b.WriteString(Underline)
	}
	return b.String()
}
