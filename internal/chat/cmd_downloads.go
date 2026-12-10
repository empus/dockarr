package chat

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/downloads"
	t "github.com/empus/dockarr/internal/irctext"
)

// snapshotCache shares one read of the download clients between every bot
// and user for 5 seconds, so ten people asking cost one read (and
// qBittorrent, which bans addresses after failed logins, is asked once).
type snapshotCache struct {
	snap downloads.Snapshot
	at   time.Time
}

func (m *Manager) snapshot(ctx context.Context) downloads.Snapshot {
	m.dlMu.Lock()
	defer m.dlMu.Unlock()
	if time.Since(m.dl.at) < 5*time.Second {
		return m.dl.snap
	}
	m.dl.snap, m.dl.at = m.d.Downloads.Snapshot(ctx), time.Now()
	return m.dl.snap
}

var dlFilters = map[string][]string{
	"state":  {downloads.Downloading, downloads.Stalled, downloads.Queued, downloads.Paused, downloads.Checking, downloads.Processing, downloads.Seeding, downloads.Done, downloads.Failed, "active"},
	"app":    {downloads.Sonarr, downloads.Radarr, "none"},
	"client": {"qbit", "qbittorrent", "sab", "sabnzbd"},
	"cat":    {"tv", "movies", "other"},
}

var dlSorts = []string{"eta", "size", "speed", "added", "progress", "name"}

func cmdDownloads(c *call) error {
	snap := c.b.m.snapshot(c.ctx)
	if len(c.args) == 0 {
		return dlSummary(c, snap)
	}
	sub, args := strings.ToLower(c.args[0]), c.args[1:]
	switch sub {
	case "list", "ls":
		if len(args) > 0 && !strings.Contains(args[0], ":") {
			args = append([]string{"state:" + args[0]}, args[1:]...)
		}
		return dlList(c, snap, args)
	case "find", "search":
		if len(args) == 0 {
			return errorf("what to find? e.g. downloads find dune* state:stalled")
		}
		return dlList(c, snap, args)
	case "show":
		if len(args) != 1 {
			return errorf("which one? downloads show <id> (the id from a list)")
		}
		return dlShow(c, snap, args[0])
	}
	return dlList(c, snap, c.args) // "downloads dune*" finds too
}

func dlSummary(c *call, snap downloads.Snapshot) error {
	var down, up int64
	for _, cl := range snap.Clients {
		down += cl.Down
		up += cl.Up
	}
	count := map[string]int{}
	var eta int64
	active := 0
	for _, d := range snap.Items {
		count[d.State]++
		if d.State != downloads.Seeding && d.State != downloads.Done {
			active++
			if d.ETA > eta {
				eta = d.ETA
			}
		}
	}
	line := t.Download + " " + t.B("Downloads") + " · " + plural(active, "active") + " · ⬇ " + t.Rate(down) + " · ⬆ " + t.Rate(up)
	if eta > 0 {
		line += " · queue ETA " + t.Duration(time.Duration(eta)*time.Second)
	}
	c.say(line)
	var parts []string
	for _, s := range []struct{ state, emoji, label, colour string }{
		{downloads.Downloading, "⬇", "downloading", ""}, {downloads.Queued, "⏸", "queued", ""},
		{downloads.Stalled, t.Warn, "stalled", t.Orange}, {downloads.Failed, t.Problem, "failed", t.Red},
		{downloads.Processing, "📦", "unpacking", ""}, {downloads.Checking, t.Wait, "checking", ""},
		{downloads.Paused, "⏯", "paused", ""}, {downloads.Seeding, "🌱", "seeding", ""},
	} {
		if n := count[s.state]; n > 0 {
			p := fmt.Sprintf("%d %s", n, s.label)
			if s.colour != "" {
				p = t.C(s.colour, p)
			}
			parts = append(parts, s.emoji+" "+p)
		}
	}
	if len(parts) > 0 {
		c.say("   " + strings.Join(parts, " · "))
	}
	for _, cl := range snap.Clients {
		if cl.Error != "" {
			c.say(t.Warn + " " + cl.Name + ": " + t.Clean(cl.Error, 150))
		}
	}
	if len(snap.Items) > 0 {
		c.say(t.C(t.Grey, "downloads list [state] · downloads find <pattern> · help downloads"))
	}
	return nil
}

// dlName is what a download is called in lists: the series or film, else
// the release.
func dlName(d downloads.Download) string {
	if d.Media != nil && d.Media.Title != "" {
		return d.Media.Title
	}
	return d.Name
}

func dlMatches(d downloads.Download, q query) bool {
	if q.match != nil && !q.match.MatchString(dlName(d)) && !q.match.MatchString(d.Name) {
		return false
	}
	for k, v := range q.filters {
		switch k {
		case "state":
			if v == "active" && (d.State == downloads.Seeding || d.State == downloads.Done) || v != "active" && d.State != v {
				return false
			}
		case "app":
			app := "none"
			if d.Media != nil {
				app = d.Media.App
			}
			if app != v {
				return false
			}
		case "client":
			if !strings.HasPrefix(d.Client, strings.TrimSuffix(strings.TrimSuffix(v, "ittorrent"), "nzbd")) {
				return false
			}
		case "cat":
			cat := "other"
			if d.Media != nil {
				cat = map[string]string{downloads.Sonarr: "tv", downloads.Radarr: "movies"}[d.Media.App]
			}
			if cat != v {
				return false
			}
		}
	}
	return true
}

// rankState puts problems first.
func rankState(s string) int {
	return slices.Index([]string{downloads.Failed, downloads.Stalled, downloads.Downloading, downloads.Processing,
		downloads.Checking, downloads.Queued, downloads.Paused, downloads.Done, downloads.Seeding}, s)
}

func dlList(c *call, snap downloads.Snapshot, args []string) error {
	q, err := parseQuery(args, dlFilters, dlSorts)
	if err != nil {
		return err
	}
	var items []downloads.Download
	for _, d := range snap.Items {
		if dlMatches(d, q) {
			items = append(items, d)
		}
	}
	if len(items) == 0 {
		c.say(t.Search + " No downloads match.")
		return nil
	}
	sortDownloads(items, q.sort)
	// One line per series and season, so a season pack is one entry.
	groups := groupBy(items, func(d downloads.Download) string {
		if d.Media == nil || d.Media.App != downloads.Sonarr {
			return ""
		}
		return d.Media.Title + "\x00" + seasonOf(d.Media.Detail)
	})
	rows := make([][]string, len(groups))
	marks := make([]string, len(groups))
	for i, g := range groups {
		rows[i], marks[i] = dlRow(g.items)
	}
	lines := t.Table([]t.Col{{}, {Max: 34}, {}, {Right: true}, {Right: true}, {}}, rows)
	for i := range lines {
		lines[i] = marks[i] + " " + lines[i]
	}
	c.say(t.Rule(t.Download + " Downloads"))
	c.list("downloads", "narrow with find, or downloads show <id>", lines)
	return nil
}

func sortDownloads(items []downloads.Download, by string) {
	switch by {
	case "size":
		slices.SortStableFunc(items, func(a, b downloads.Download) int { return cmp.Compare(b.Size, a.Size) })
	case "speed":
		slices.SortStableFunc(items, func(a, b downloads.Download) int { return cmp.Compare(b.Down, a.Down) })
	case "added":
		slices.SortStableFunc(items, func(a, b downloads.Download) int { return cmp.Compare(b.Added, a.Added) })
	case "progress":
		slices.SortStableFunc(items, func(a, b downloads.Download) int { return cmp.Compare(b.Progress, a.Progress) })
	case "name":
		sortBy(items, func(d downloads.Download) string { return strings.ToLower(dlName(d)) })
	default: // problems first, then the soonest done
		slices.SortStableFunc(items, func(a, b downloads.Download) int {
			if r := rankState(a.State) - rankState(b.State); r != 0 {
				return r
			}
			return cmp.Compare(etaKey(a), etaKey(b))
		})
	}
}

func etaKey(d downloads.Download) int64 {
	if d.ETA < 0 {
		return 1 << 40
	}
	return d.ETA
}

// seasonOf is "S04" from Sonarr's "S04E10 · Title" or "S04 · 10 episodes".
func seasonOf(detail string) string {
	if len(detail) >= 3 && detail[0] == 'S' {
		end := 1
		for end < len(detail) && detail[end] >= '0' && detail[end] <= '9' {
			end++
		}
		return detail[:end]
	}
	return detail
}

// shortID is a download's short ID: the start of its hash or job ID.
func shortID(d downloads.Download) string {
	id := strings.TrimPrefix(strings.ToLower(d.ID), "sabnzbd_nzo_")
	return id[:min(len(id), 4)]
}

// dlRow is one list row for a download, or a group of a season's episodes.
func dlRow(g []downloads.Download) ([]string, string) {
	d := g[0]
	name := dlName(d)
	emoji := t.Download
	if d.Media != nil {
		if d.Media.App == downloads.Sonarr {
			emoji = t.TV
			if s := seasonOf(d.Media.Detail); s != "" {
				name += " " + s
			}
		} else {
			emoji = t.Movie
		}
	}
	var size, done, speed, eta int64
	for _, x := range g {
		size += x.Size
		done += x.Done
		speed += x.Down
		eta = max(eta, x.ETA)
	}
	if len(g) > 1 {
		name += " · " + plural(len(g), "ep")
	} else if d.Media != nil && d.Media.App == downloads.Sonarr && strings.Contains(d.Media.Detail, "E") {
		name = dlName(d) + " " + strings.SplitN(d.Media.Detail, " ", 2)[0]
	}
	frac := 0.0
	if size > 0 {
		frac = float64(done) / float64(size)
	}
	mark := emoji
	state := d.State
	switch d.State {
	case downloads.Failed:
		mark, state = t.Problem, t.C(t.Red, "failed")
	case downloads.Stalled:
		mark, state = t.Warn, t.C(t.Orange, "stalled")
	case downloads.Downloading:
		state = t.Rate(speed)
		if eta > 0 {
			state += " ETA " + t.Duration(time.Duration(eta)*time.Second)
		}
	}
	return []string{t.C(t.Grey, shortID(d)), t.Clean(name, 60), t.Bar(frac, 10), t.Pct(frac * 100), t.Size(size), state}, mark
}

func dlShow(c *call, snap downloads.Snapshot, id string) error {
	id = strings.ToLower(id)
	var found []downloads.Download
	for _, d := range snap.Items {
		if strings.HasPrefix(shortID(d), id) || strings.HasPrefix(strings.ToLower(d.ID), id) {
			found = append(found, d)
		}
	}
	switch {
	case len(found) == 0:
		return errorf("no download %q: its id is the first column of a list", t.Clean(id, 20))
	case len(found) > 1 && len(found[0].ID) > 0 && found[0].ID != found[1].ID:
		return errorf("%q matches %d downloads; give more of the id", t.Clean(id, 20), len(found))
	}
	d := found[0]
	c.say(t.Download + " " + t.B(t.Clean(dlName(d), 80)) + " " + t.C(t.Grey, shortID(d)))
	c.say("   " + t.Clean(d.Name, 200))
	parts := []string{d.State, t.Bar(d.Progress, 10) + " " + t.Pct(d.Progress*100), t.Size(d.Done) + " of " + t.Size(d.Size)}
	if d.Down > 0 {
		parts = append(parts, "⬇ "+t.Rate(d.Down))
	}
	if d.ETA > 0 {
		parts = append(parts, "ETA "+t.Duration(time.Duration(d.ETA)*time.Second))
	}
	if d.Client == downloads.Qbit {
		parts = append(parts, fmt.Sprintf("%d seeds · %d peers", d.Seeds, d.Peers))
	}
	c.say("   " + t.Join(parts...))
	if m := d.Media; m != nil {
		c.say("   " + t.C(t.Grey, t.Join(t.Clean(m.Detail, 80), m.Quality, m.Indexer, m.State)))
		for _, msg := range m.Messages {
			c.say("   " + t.Warn + " " + t.Clean(msg, 200))
		}
	}
	if d.Message != "" {
		c.say("   " + t.Info + " " + t.Clean(d.Message, 200))
	}
	return nil
}
