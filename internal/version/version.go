// Package version compares image tags. Two tags compare only when they have
// the same shape, the same text with numbers in the same places (e.g.
// 4.0.20.3014-ls8 and 4.0.21.3020-ls9), so a tag like latest, develop or a
// beta of another series is never taken for a newer release. A commit hash
// inside a tag (Plex's 1.43.6.11212-fa660d0cd-ls336) is ignored.
package version

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	sep    = regexp.MustCompile(`[-._+]`)
	prefix = regexp.MustCompile(`^([a-zA-Z]*)(\d+)$`)
	hash   = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
)

// parse returns a tag's shape and its numbers.
func parse(tag string) (string, []int) {
	var shape strings.Builder
	var nums []int
	parts := sep.Split(tag, -1)
	seps := sep.FindAllString(tag, -1)
	for i, p := range parts {
		switch m := prefix.FindStringSubmatch(p); {
		case m != nil:
			n, _ := strconv.Atoi(m[2])
			shape.WriteString(m[1] + "#")
			nums = append(nums, n)
		case hash.MatchString(p) && strings.ContainsAny(p, "abcdef"):
			shape.WriteString("@")
		default:
			shape.WriteString(p)
		}
		if i < len(seps) {
			shape.WriteString(seps[i])
		}
	}
	return shape.String(), nums
}

// Newer reports whether tag is a later release than than, of the same shape.
func Newer(tag, than string) bool {
	s1, n1 := parse(tag)
	s2, n2 := parse(than)
	return s1 == s2 && len(n1) > 0 && slices.Compare(n1, n2) > 0
}

// Latest returns the newest of tags that's newer than current, or "".
func Latest(current string, tags []string) string {
	best := current
	for _, t := range tags {
		if Newer(t, best) {
			best = t
		}
	}
	if best == current {
		return ""
	}
	return best
}

// Major reports whether to's first number differs from from's, which
// usually means bigger changes.
func Major(from, to string) bool {
	_, a := parse(from)
	_, b := parse(to)
	return len(a) > 0 && len(b) > 0 && a[0] != b[0]
}
