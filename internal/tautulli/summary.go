package tautulli

import (
	"cmp"
	"slices"
	"time"
)

// Tally is a number of plays and the time watched.
type Tally struct {
	Plays   int   `json:"plays"`
	Seconds int64 `json:"seconds"`
}

func (t *Tally) add(p Play) {
	t.Plays++
	t.Seconds += int64(p.PlaySeconds)
}

// Series is one stacked series of a chart: a value per category.
type Series struct {
	Key    string  `json:"key" doc:"Stable identity, e.g. movie or transcode"`
	Label  string  `json:"label"`
	Values []Tally `json:"values"`
}

// Chart is a stacked chart over periods: Categories are the periods' first
// days (YYYY-MM-DD).
type Chart struct {
	Categories []string `json:"categories"`
	Series     []Series `json:"series"`
}

// Share is one platform's plays.
type Share struct {
	Name string `json:"name"`
	Tally
}

// UserTally is one user's plays in the range.
type UserTally struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Thumb      string `json:"thumb" doc:"Avatar URL, if the user has one"`
	LastPlayed int64  `json:"lastPlayed" doc:"Unix time"`
	Platform   string `json:"platform" doc:"Their most used platform"`
	Titles     int    `json:"titles" doc:"Different things watched"`
	Transcodes int    `json:"transcodes" doc:"Plays that were transcoded"`
	Tally
}

// Totals are the range's headline numbers.
type Totals struct {
	Tally
	Users      int `json:"users"`
	Titles     int `json:"titles"`
	Transcodes int `json:"transcodes"`
}

// Summary is everything the Statistics page charts for a range.
type Summary struct {
	From        string      `json:"from" doc:"First day, YYYY-MM-DD (the first play's for all time)"`
	To          string      `json:"to" doc:"Last day, YYYY-MM-DD"`
	Granularity string      `json:"granularity" enum:"day,week,month" doc:"The period of the charts' categories"`
	Partial     bool        `json:"partial" doc:"There were too many plays to read them all; the oldest are left out"`
	Totals      Totals      `json:"totals"`
	Media       Chart       `json:"media" doc:"Plays per period by media type"`
	Streams     Chart       `json:"streams" doc:"Plays per period by how they were streamed"`
	Heatmap     [][]Tally   `json:"heatmap" doc:"[weekday, Sunday first][hour] in the viewer's time zone"`
	Platforms   []Share     `json:"platforms" doc:"Most plays first"`
	Users       []UserTally `json:"users" doc:"Most plays first"`
	Cards       []Card      `json:"cards" doc:"Tautulli's top lists for the range"`
	Since       int64       `json:"since" doc:"Unix time of the first play Tautulli recorded (0 if none)"`
}

var (
	mediaKinds  = [][2]string{{"movie", "Movies"}, {"episode", "TV"}, {"track", "Music"}, {"live", "Live TV"}, {"other", "Other"}}
	streamKinds = [][2]string{{"direct play", "Direct play"}, {"copy", "Direct stream"}, {"transcode", "Transcode"}}
)

func mediaKind(p Play) string {
	if p.Live == 1 {
		return "live"
	}
	switch p.MediaType {
	case "movie", "episode", "track":
		return string(p.MediaType)
	}
	return "other"
}

func streamKind(p Play) string {
	if p.Decision == "copy" || p.Decision == "transcode" {
		return string(p.Decision)
	}
	return "direct play"
}

// Summarize charts the plays that fall in r. users names and pictures them.
func Summarize(plays []Play, r Range, users []User) Summary {
	in := slices.DeleteFunc(slices.Clone(plays), func(p Play) bool { return !r.Contains(int64(p.Started)) })
	from := r.From
	if r.All() {
		from = r.To
		for _, p := range in {
			from = minDay(from, time.Unix(int64(p.Started), 0).In(r.Loc))
		}
	}
	s := Summary{From: from.Format(day), To: r.To.Format(day), Granularity: granularity(from, r.To),
		Heatmap: make([][]Tally, 7), Platforms: []Share{}, Users: []UserTally{}, Cards: []Card{}}
	for i := range s.Heatmap {
		s.Heatmap[i] = make([]Tally, 24)
	}
	periods := s.periods(from, r.To)
	index := map[string]int{}
	for i, p := range periods {
		index[p] = i
	}
	s.Media = Chart{Categories: periods}
	s.Streams = Chart{Categories: periods}
	media := tallies(mediaKinds, len(periods))
	streams := tallies(streamKinds, len(periods))

	platforms := map[string]*Tally{}
	byUser := map[int]*userAcc{}
	titles := map[int]bool{}
	for _, p := range in {
		t := time.Unix(int64(p.Started), 0).In(r.Loc)
		i := index[s.period(t)]
		media[mediaKind(p)][i].add(p)
		streams[streamKind(p)][i].add(p)
		s.Heatmap[t.Weekday()][t.Hour()].add(p)
		s.Totals.add(p)
		titles[int(p.RatingKey)] = true
		if streamKind(p) == "transcode" {
			s.Totals.Transcodes++
		}
		name := string(p.Platform)
		if platforms[name] == nil {
			platforms[name] = &Tally{}
		}
		platforms[name].add(p)
		u := byUser[int(p.UserID)]
		if u == nil {
			u = &userAcc{UserTally: UserTally{ID: int(p.UserID), Name: string(p.User)}, platforms: map[string]int{}, titles: map[int]bool{}}
			byUser[int(p.UserID)] = u
		}
		u.add(p)
	}
	s.Totals.Users, s.Totals.Titles = len(byUser), len(titles)
	s.Media.Series = series(mediaKinds, media, true)
	s.Streams.Series = series(streamKinds, streams, false)
	for name, t := range platforms {
		s.Platforms = append(s.Platforms, Share{name, *t})
	}
	slices.SortFunc(s.Platforms, func(a, b Share) int { return cmp.Or(b.Plays-a.Plays, cmp.Compare(a.Name, b.Name)) })
	thumbs := map[int]string{}
	for _, u := range users {
		thumbs[int(u.ID)] = string(u.Thumb)
	}
	for _, u := range byUser {
		s.Users = append(s.Users, u.result(thumbs[u.ID]))
	}
	slices.SortFunc(s.Users, func(a, b UserTally) int { return cmp.Or(b.Plays-a.Plays, cmp.Compare(a.Name, b.Name)) })
	return s
}

type userAcc struct {
	UserTally
	platforms map[string]int
	titles    map[int]bool
}

func (u *userAcc) add(p Play) {
	u.Tally.add(p)
	u.LastPlayed = max(u.LastPlayed, int64(p.Started))
	u.platforms[string(p.Platform)]++
	u.titles[int(p.RatingKey)] = true
	if streamKind(p) == "transcode" {
		u.Transcodes++
	}
}

func (u *userAcc) result(thumb string) UserTally {
	out := u.UserTally
	out.Titles = len(u.titles)
	best := 0
	for name, n := range u.platforms {
		if n > best || (n == best && name < out.Platform) {
			out.Platform, best = name, n
		}
	}
	if len(thumb) > 4 && thumb[:4] == "http" {
		out.Thumb = thumb // Tautulli's default is a path in its own UI
	}
	return out
}

func tallies(kinds [][2]string, n int) map[string][]Tally {
	out := map[string][]Tally{}
	for _, k := range kinds {
		out[k[0]] = make([]Tally, n)
	}
	return out
}

// series lists the kinds in their fixed order, leaving out empty ones when
// sparse (e.g. no music) so the legend shows only what was watched.
func series(kinds [][2]string, values map[string][]Tally, sparse bool) []Series {
	out := []Series{}
	for _, k := range kinds {
		v := values[k[0]]
		if sparse && !slices.ContainsFunc(v, func(t Tally) bool { return t.Plays > 0 }) {
			continue
		}
		out = append(out, Series{k[0], k[1], v})
	}
	return out
}

// granularity keeps charts readable: days up to three months, weeks up to
// two years, else months.
func granularity(from, to time.Time) string {
	switch days := to.Sub(from).Hours() / 24; {
	case days <= 92:
		return "day"
	case days <= 731:
		return "week"
	}
	return "month"
}

// period is the first day of the period t falls in. Weeks start on Monday.
func (s Summary) period(t time.Time) string {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	switch s.Granularity {
	case "week":
		d = d.AddDate(0, 0, -(int(d.Weekday())+6)%7)
	case "month":
		d = d.AddDate(0, 0, 1-d.Day())
	}
	return d.Format(day)
}

// periods are every period from one day to another, so gaps show as zero.
func (s Summary) periods(from, to time.Time) []string {
	out := []string{}
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if p := s.period(d); len(out) == 0 || out[len(out)-1] != p {
			out = append(out, p)
		}
	}
	return out
}

func minDay(a, t time.Time) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	if d.Before(a) {
		return d
	}
	return a
}
