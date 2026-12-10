package irctext

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"Dune\r\nQUIT :bye":            "Dune QUIT :bye",
		"  a\x00b  ":                   "a b",
		"\x02bold\x02 \x0304red\x03 x": "bold red x",
		"tab\there":                    "tab here",
	} {
		if got := Clean(in, 0); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Clean("abcdefgh", 4); got != "abcd…" {
		t.Errorf("Clean cut = %q", got)
	}
	if got := Clean("abcd", 4); got != "abcd" {
		t.Errorf("Clean exact = %q", got)
	}
}

func TestRender(t *testing.T) {
	s := OK + " " + B("sonarr") + " " + C(Green, "ok")
	if got := Render(s, Style{Format: true, Emoji: true}); got != s {
		t.Errorf("full = %q", got)
	}
	if got := Render(s, Style{}); got != "sonarr ok" {
		t.Errorf("plain = %q", got)
	}
	if got := Render(s, Style{Emoji: true}); got != OK+" sonarr ok" {
		t.Errorf("no format = %q", got)
	}
}

func TestWidthAndTable(t *testing.T) {
	if w := Width("abc"); w != 3 {
		t.Errorf("ascii = %d", w)
	}
	if w := Width("進撃"); w != 4 {
		t.Errorf("wide = %d", w)
	}
	if w := Width(Warn); w != 2 {
		t.Errorf("emoji with VS16 = %d", w)
	}
	if w := Width(B("ab")); w != 2 {
		t.Errorf("codes = %d", w)
	}
	rows := Table([]Col{{}, {Right: true}, {}}, [][]string{{"sonarr", "4.0.14", "ok"}, {"qbittorrent", "5.1", "slow"}})
	want := []string{"sonarr       4.0.14  ok", "qbittorrent     5.1  slow"}
	if strings.Join(rows, "\n") != strings.Join(want, "\n") {
		t.Errorf("table =\n%s\nwant\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
	if got := Fit("Severance", 5); got != "Seve…" {
		t.Errorf("Fit = %q", got)
	}
	if got := Bar(0.71, 10); got != "███████░░░" {
		t.Errorf("Bar = %q", got)
	}
}

func TestUnits(t *testing.T) {
	cases := map[string]string{
		Size(842_000_000):           "842 MB",
		Size(8_400_000_000):         "8.4 GB",
		Size(512):                   "512 B",
		Rate(42_100_000):            "42.1 MB/s",
		Rate(512_000):               "512 kB/s",
		Duration(4 * time.Minute):   "4m",
		Duration(192 * time.Minute): "3h 12m",
		Duration(52 * time.Hour):    "2d 4h",
		Duration(10 * time.Second):  "<1m",
		Pct(71.2):                   "71%",
		Pct(7.46):                   "7.5%",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	now := time.Now()
	if got := Ago(now.Add(-12*time.Minute), now); got != "12m ago" {
		t.Errorf("Ago = %q", got)
	}
}

func TestSplit(t *testing.T) {
	text := B("Downloads") + " " + strings.Repeat("word ", 30)
	lines := Split(text, 40)
	for _, l := range lines {
		if len(l) > 40 {
			t.Errorf("line over budget (%d): %q", len(l), l)
		}
	}
	if len(lines) < 4 {
		t.Errorf("lines = %d", len(lines))
	}
	// Colour open at the break is opened again.
	lines = Split(C(Red, strings.Repeat("abc ", 20)), 40)
	if !strings.HasPrefix(lines[1], "\x0304") {
		t.Errorf("second line doesn't reopen the colour: %q", lines[1])
	}
	// A long word breaks between characters, not inside one.
	lines = Split(strings.Repeat("é", 50), 33)
	for _, l := range lines {
		if !utf8.ValidString(l) || len(l) > 33 {
			t.Errorf("bad line %q", l)
		}
	}
	if got := Split("a\nb", 100); len(got) != 2 {
		t.Errorf("line breaks = %q", got)
	}
}

func FuzzSplit(f *testing.F) {
	f.Add("hello \x02world\x02 \x0304,01red\x03 進撃の巨人 ✅ done", 40)
	f.Add(strings.Repeat("x", 600), 100)
	f.Fuzz(func(t *testing.T, s string, budget int) {
		if !utf8.ValidString(s) || budget < 0 || budget > 1000 {
			return
		}
		b := max(budget, 32)
		lines := Split(s, budget)
		var kept int
		for _, l := range lines {
			if len(l) > b {
				t.Fatalf("line over %d bytes: %q", b, l)
			}
			if !utf8.ValidString(l) {
				t.Fatalf("invalid UTF-8: %q", l)
			}
			kept += len(strings.ReplaceAll(Strip(l), " ", ""))
		}
		if want := len(strings.ReplaceAll(strings.ReplaceAll(Strip(s), " ", ""), "\n", "")); kept != want {
			t.Fatalf("text lost or added: kept %d of %d bytes", kept, want)
		}
	})
}

func FuzzClean(f *testing.F) {
	f.Add("a\r\nPRIVMSG #x :hi\x00", 10)
	f.Fuzz(func(t *testing.T, s string, n int) {
		if n < 0 || n > 500 {
			return
		}
		out := Clean(s, n)
		if strings.ContainsAny(out, "\r\n\x00") {
			t.Fatalf("Clean left a control character: %q", out)
		}
	})
}
