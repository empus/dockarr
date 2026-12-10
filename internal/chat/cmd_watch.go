package chat

import (
	"strconv"
	"strings"

	t "github.com/empus/dockarr/internal/irctext"
	"github.com/empus/dockarr/internal/requests"
)

// watchMost is how many Plex links one watch gives.
const watchMost = 3

// cmdWatch links to a film or show in Plex's web app: one picked from the
// last search by number, or what a title search finds in Plex.
func cmdWatch(c *call) error {
	pick, ok, err := picked(c, c.args, "watch")
	if err != nil {
		return err
	}
	if ok {
		if pick.Plex == "" {
			return errorf("%s isn't in Plex%s", titleYear(pick.Title, pick.Year), notYet(pick))
		}
		c.say(plexLine(pick))
		return nil
	}
	kind, args := kindArg(c.args)
	res, err := search(c, kind, args)
	if err != nil {
		return err
	}
	if len(res) == 0 {
		return errorf("nothing found")
	}
	if res[0].Plex == "" {
		return errorf("%s isn't in Plex%s", titleYear(res[0].Title, res[0].Year), notYet(res[0]))
	}
	for i, r := range res {
		if i == watchMost || r.Plex == "" {
			break
		}
		c.say(plexLine(r))
	}
	return nil
}

func plexLine(r requests.Result) string {
	return t.Play + " " + kindEmoji(r.Type) + " " + t.B(titleYear(r.Title, r.Year)) + " in Plex: " + t.Clean(r.Plex, 300)
}

// notYet says what's next for a film or show Plex doesn't have.
func notYet(r requests.Result) string {
	switch r.Status {
	case requests.StatusPending:
		return " yet: it's waiting for approval"
	case requests.StatusProcessing:
		return " yet: it's on its way"
	}
	return ": request it with " + t.B("request "+r.Type+" "+t.Clean(r.Title, 80))
}

// picked is the result a lone number picks from the caller's last search;
// ok is false when the arguments aren't a number.
func picked(c *call, args []string, verb string) (r requests.Result, ok bool, err error) {
	n, err := strconv.Atoi(args[0])
	if err != nil || len(args) != 1 {
		return r, false, nil
	}
	last := c.b.lastSearch(c.msg.Nick)
	if n < 1 || n > len(last) {
		return r, false, errorf("search first, then %s a number from its results", verb)
	}
	return last[n-1], true, nil
}

// kindArg takes a leading movie or tv off a title.
func kindArg(args []string) (kind string, rest []string) {
	switch strings.ToLower(args[0]) {
	case "movie", "film":
		return "movie", args[1:]
	case "tv", "show", "series":
		return "tv", args[1:]
	}
	return "", args
}
