package chat

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// maxPattern is the longest search pattern accepted.
const maxPattern = 100

// globRegexp turns a pattern with * and ? into a case-insensitive regular
// expression. Without wildcards it matches anywhere (a substring); with
// them, the whole text. Go's regexp runs in linear time, so no pattern can
// stall the bot.
func globRegexp(p string) (*regexp.Regexp, error) {
	if len(p) > maxPattern {
		return nil, errorf("that pattern is too long (%d characters at most)", maxPattern)
	}
	var b strings.Builder
	b.WriteString("(?i)")
	whole := strings.ContainsAny(p, "*?")
	if whole {
		b.WriteString("^")
	}
	for _, r := range p {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	if whole {
		b.WriteString("$")
	}
	return regexp.Compile(b.String())
}

// globMatch reports whether s matches the whole of pattern (* and ?).
func globMatch(pattern, s string) bool {
	if !strings.ContainsAny(pattern, "*?") {
		return strings.EqualFold(pattern, s)
	}
	re, err := globRegexp(pattern)
	return err == nil && re.MatchString(s)
}

// query is a search: words to match, and key:value filters.
type query struct {
	match   *regexp.Regexp // nil matches everything
	filters map[string]string
	sort    string
}

// parseQuery reads "dune* state:stalled sort:size". allowed lists each
// filter's values (nil allows any value); sorts lists the sort orders.
func parseQuery(args []string, allowed map[string][]string, sorts []string) (query, error) {
	q := query{filters: map[string]string{}}
	var words []string
	for _, a := range args {
		k, v, ok := strings.Cut(a, ":")
		if !ok || strings.Contains(k, "*") {
			words = append(words, a)
			continue
		}
		k, v = strings.ToLower(k), strings.ToLower(v)
		if k == "sort" {
			if !slices.Contains(sorts, v) {
				return q, errorf("sort by %s", strings.Join(sorts, ", "))
			}
			q.sort = v
			continue
		}
		vals, known := allowed[k]
		if !known {
			keys := make([]string, 0, len(allowed))
			for key := range allowed {
				keys = append(keys, key+":")
			}
			slices.Sort(keys)
			return q, errorf("unknown filter %s: use %s", k, strings.Join(append(keys, "sort:"), " "))
		}
		if vals != nil && !slices.Contains(vals, v) {
			return q, errorf("%s: is one of %s", k, strings.Join(vals, ", "))
		}
		q.filters[k] = v
	}
	if p := strings.Join(words, " "); p != "" && p != "*" {
		re, err := globRegexp(p)
		if err != nil {
			return q, err
		}
		q.match = re
	}
	return q, nil
}

// group is items sharing a key (a series' season), with how many.
type group[T any] struct {
	key   string
	items []T
}

// groupBy keeps the order of first appearance.
func groupBy[T any](items []T, key func(T) string) []group[T] {
	idx := map[string]int{}
	var out []group[T]
	for _, it := range items {
		k := key(it)
		if k == "" {
			out = append(out, group[T]{items: []T{it}})
			continue
		}
		if i, ok := idx[k]; ok {
			out[i].items = append(out[i].items, it)
			continue
		}
		idx[k] = len(out)
		out = append(out, group[T]{key: k, items: []T{it}})
	}
	return out
}

func sortBy[T any, K cmp.Ordered](s []T, key func(T) K) {
	slices.SortStableFunc(s, func(a, b T) int { return cmp.Compare(key(a), key(b)) })
}

// plural is "1 episode" or "3 episodes".
func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}
