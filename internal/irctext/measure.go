package irctext

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Width is how many columns s takes in a monospace client: formatting codes
// take none, combining marks none, East Asian wide characters and emoji two.
func Width(s string) int {
	s = Strip(s)
	w := 0
	for i, r := range s {
		w += runeWidth(r, s[i+utf8.RuneLen(r):])
	}
	return w
}

// runeWidth is r's width; rest is what follows it, for a variation selector
// that makes a symbol an emoji.
func runeWidth(r rune, rest string) int {
	switch {
	case r == 0x200d || r == 0xfe0e || r == 0xfe0f || unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		return 0
	case strings.HasPrefix(rest, "️"):
		return 2
	case wide(r):
		return 2
	}
	return 1
}

func wide(r rune) bool {
	for _, rg := range [][2]rune{
		{0x1100, 0x115f}, {0x2e80, 0x303e}, {0x3041, 0x33ff}, {0x3400, 0x4dbf}, {0x4e00, 0x9fff},
		{0xa000, 0xa4cf}, {0xac00, 0xd7a3}, {0xf900, 0xfaff}, {0xfe30, 0xfe4f}, {0xff00, 0xff60},
		{0xffe0, 0xffe6}, {0x1f300, 0x1f64f}, {0x1f680, 0x1f6ff}, {0x1f900, 0x1f9ff}, {0x1fa70, 0x1faff},
		{0x20000, 0x3fffd},
	} {
		if r >= rg[0] && r <= rg[1] {
			return true
		}
	}
	return false
}

// Fit cuts s to at most w columns, ending it with "…" when it's cut. Any
// formatting still open where it's cut is closed.
func Fit(s string, w int) string {
	if Width(s) <= w {
		return s
	}
	var b strings.Builder
	used, codes := 0, false
	for i := 0; i < len(s); {
		if n := codeLen(s, i); n > 0 {
			b.WriteString(s[i : i+n])
			i += n
			codes = true
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		rw := runeWidth(r, s[i+size:])
		if used+rw > w-1 {
			break
		}
		b.WriteString(s[i : i+size])
		used += rw
		i += size
	}
	if codes {
		b.WriteString(Reset)
	}
	return b.String() + "…"
}

// codeLen is the length of the formatting code at s[i], or 0.
func codeLen(s string, i int) int {
	switch s[i] {
	case 0x02, 0x0f, 0x11, 0x16, 0x1d, 0x1e, 0x1f:
		return 1
	case 0x03:
		return skipColour(s, i) - i + 1
	case 0x04:
		return skipHexColour(s, i) - i + 1
	}
	return 0
}

// Pad adds spaces after s up to w columns.
func Pad(s string, w int) string {
	if n := w - Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// PadLeft adds spaces before s up to w columns.
func PadLeft(s string, w int) string {
	if n := w - Width(s); n > 0 {
		return strings.Repeat(" ", n) + s
	}
	return s
}

// Col is a table column: its widest (cells are cut to it; 0 is no limit)
// and whether it's right-aligned (numbers).
type Col struct {
	Max   int
	Right bool
}

// Table lays rows out in aligned columns two spaces apart. The last column
// isn't padded. Put an emoji before a row's first cell, not in a column.
func Table(cols []Col, rows [][]string) []string {
	width := make([]int, len(cols))
	cells := make([][]string, len(rows))
	for i, row := range rows {
		cells[i] = make([]string, len(cols))
		for j := range cols {
			if j >= len(row) {
				continue
			}
			c := row[j]
			if cols[j].Max > 0 {
				c = Fit(c, cols[j].Max)
			}
			cells[i][j] = c
			width[j] = max(width[j], Width(c))
		}
	}
	out := make([]string, len(rows))
	for i, row := range cells {
		parts := make([]string, len(row))
		for j, c := range row {
			switch {
			case cols[j].Right:
				parts[j] = PadLeft(c, width[j])
			case j < len(row)-1:
				parts[j] = Pad(c, width[j])
			default:
				parts[j] = c
			}
		}
		out[i] = strings.TrimRight(strings.Join(parts, "  "), " ")
	}
	return out
}

// Bar is a progress bar of w cells for a fraction from 0 to 1.
func Bar(frac float64, w int) string {
	n := int(frac*float64(w) + 0.5)
	n = min(max(n, 0), w)
	return strings.Repeat("█", n) + strings.Repeat("░", w-n)
}

// Rule is a section header: the title in bold and a line after it.
func Rule(title string) string {
	return B(title) + " " + strings.Repeat("─", max(3, 30-Width(title)))
}

// Join puts parts on one line with " · " between them, skipping empty ones.
func Join(parts ...string) string {
	kept := parts[:0:0]
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " · ")
}

// Sep is the separator between sections of one line.
const Sep = " │ "
