package chat

import (
	"slices"
	"strconv"
	"strings"
)

// parseSeasons reads which seasons to request: "s1", "1", "S01", ranges
// ("1-3", "s1-s3"), lists ("s1,3,5", "1-3,5"), "all" or "latest". have is
// the show's seasons. It returns nil for all of them.
func parseSeasons(s string, have []int) ([]int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(have) == 0 {
		return nil, errorf("Seerr doesn't list any seasons for this show yet")
	}
	switch s {
	case "", "all":
		return nil, nil
	case "latest", "last":
		return []int{slices.Max(have)}, nil
	}
	var out []int
	for _, part := range strings.Split(s, ",") {
		from, to, isRange := strings.Cut(part, "-")
		a, err := seasonNumber(from)
		if err != nil {
			return nil, err
		}
		b := a
		if isRange {
			if b, err = seasonNumber(to); err != nil {
				return nil, err
			}
		}
		if b < a {
			return nil, errorf("%s counts backwards", part)
		}
		if b-a > 100 {
			return nil, errorf("%s is too wide a range", part)
		}
		for n := a; n <= b; n++ {
			if !slices.Contains(have, n) {
				return nil, errorf("there's no season %d (the show has %s)", n, seasonList(have))
			}
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

func seasonNumber(s string) (int, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "s")
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 1000 {
		return 0, errorf("%q isn't a season: use s1, 1-3, s1,3,5, all or latest", s)
	}
	return n, nil
}

// seasonList is "1–5" for a run, or "1, 3, 5".
func seasonList(ns []int) string {
	if len(ns) == 0 {
		return "none"
	}
	ns = slices.Sorted(slices.Values(ns))
	var parts []string
	for i := 0; i < len(ns); {
		j := i
		for j+1 < len(ns) && ns[j+1] == ns[j]+1 {
			j++
		}
		if j > i {
			parts = append(parts, strconv.Itoa(ns[i])+"–"+strconv.Itoa(ns[j]))
		} else {
			parts = append(parts, strconv.Itoa(ns[i]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

// looksLikeSeasons reports whether s reads as a season selection, so
// "request tv severance s1-2" can tell the title from the seasons. A lone
// bare number ("1917") is taken as part of a title; "s24" is a season.
func looksLikeSeasons(s string) bool {
	s = strings.ToLower(s)
	if s == "all" || s == "latest" {
		return true
	}
	if !strings.HasPrefix(s, "s") && !strings.ContainsAny(s, "-,") {
		return false
	}
	for _, part := range strings.Split(s, ",") {
		from, to, isRange := strings.Cut(part, "-")
		if _, err := seasonNumber(from); err != nil {
			return false
		}
		if _, err := seasonNumber(to); isRange && err != nil {
			return false
		}
	}
	return true
}
