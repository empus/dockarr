package chat

import (
	"strconv"
	"time"

	t "github.com/empus/dockarr/internal/irctext"
)

// cmdUpcoming lists episodes airing in the next few days, grouped by day.
func cmdUpcoming(c *call) error {
	days := 2
	if len(c.args) > 0 {
		n, err := strconv.Atoi(c.args[0])
		if err != nil || n < 1 || n > 14 {
			return errorf("upcoming takes a number of days, 1 to 14")
		}
		days = n
	}
	eps, err := c.b.m.d.Downloads.Upcoming(c.ctx, days)
	if err != nil {
		return err
	}
	if len(eps) == 0 {
		c.say(t.Calendar + " Nothing airing in the next " + plural(days, "day") + ".")
		return nil
	}
	loc := c.b.m.d.System.Location(c.ctx)
	var lines []string
	day := ""
	for _, e := range eps {
		at := e.Air.In(loc)
		if d := at.Format("Mon 2 Jan"); d != day {
			day = d
			lines = append(lines, t.B(d))
		}
		mark := ""
		if e.HasFile {
			mark = " " + t.C(t.Green, "✓")
		}
		lines = append(lines, "  "+at.Format("15:04")+"  "+t.Clean(e.Series, 40)+" "+t.B(e.Code)+" "+t.C(t.Grey, t.Clean(e.Title, 40))+mark)
	}
	c.say(t.Rule(t.Calendar + " Airing in the next " + plural(days, "day")))
	c.list("lines", "", lines)
	return nil
}

// cmdRecent lists what was added to Plex lately.
func cmdRecent(c *call) error {
	added, err := c.b.m.d.System.RecentlyAdded(c.ctx, 15)
	if err != nil {
		return err
	}
	if len(added) == 0 {
		c.say(t.New + " Nothing added lately.")
		return nil
	}
	rows := make([][]string, len(added))
	for i, a := range added {
		emoji := t.Movie
		if a.Type == "episode" || a.Type == "show" || a.Type == "season" {
			emoji = t.TV
		}
		rows[i] = []string{emoji + " " + t.Clean(a.Title, 60), t.C(t.Grey, t.Ago(a.At, time.Now()))}
	}
	c.say(t.Rule(t.New + " Recently added"))
	c.list("items", "", t.Table([]t.Col{{Max: 60}, {}}, rows))
	return nil
}

// cmdStreams lists who's watching what on Plex.
func cmdStreams(c *call) error {
	streams, err := c.b.m.d.System.Streams(c.ctx)
	if err != nil {
		return err
	}
	if len(streams) == 0 {
		c.say(t.Play + " Nobody's watching anything.")
		return nil
	}
	transcodes := 0
	rows := make([][]string, len(streams))
	for i, s := range streams {
		how := "direct"
		if s.Transcode {
			how = t.C(t.Orange, "transcode")
			transcodes++
		}
		state := ""
		if s.State == "paused" {
			state = " ⏸"
		}
		rows[i] = []string{t.B(t.Clean(s.User, 20)), t.Clean(s.Title, 50) + state, t.Bar(s.Progress, 8), t.Clean(s.Quality, 12), how}
	}
	head := t.Play + " " + plural(len(streams), "stream")
	if transcodes > 0 {
		head = t.Join(head, strconv.Itoa(transcodes)+" transcoding")
	}
	c.say(head)
	c.list("streams", "", t.Table([]t.Col{{Max: 20}, {Max: 50}, {}, {}, {}}, rows))
	return nil
}
