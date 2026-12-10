package chat

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	t "github.com/empus/dockarr/internal/irctext"
	"github.com/empus/dockarr/internal/requests"
)

// searchKept is how long search results can be picked by number.
const searchKept = 10 * time.Minute

// searchResults are a user's last search, to request by number.
type searchResults struct {
	results []requests.Result
	at      time.Time
}

func (b *bot) saveSearch(nick string, r []requests.Result) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.searches == nil {
		b.searches = map[string]searchResults{}
	}
	b.searches[strings.ToLower(nick)] = searchResults{r, time.Now()}
}

func (b *bot) lastSearch(nick string) []requests.Result {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.searches[strings.ToLower(nick)]
	if time.Since(s.at) > searchKept {
		return nil
	}
	return s.results
}

func statusWord(status int) string {
	switch status {
	case requests.StatusAvailable:
		return t.C(t.Green, "available")
	case requests.StatusPartial:
		return t.C(t.Green, "partly available")
	case requests.StatusPending:
		return t.C(t.Orange, "requested")
	case requests.StatusProcessing:
		return t.C(t.Orange, "not in Plex yet")
	case requests.StatusBlocked:
		return t.C(t.Red, "blocked")
	}
	return ""
}

func kindEmoji(kind string) string {
	if kind == "tv" {
		return t.TV
	}
	return t.Movie
}

func titleYear(title, year string) string {
	title = t.Clean(title, 80)
	if year != "" {
		return title + " (" + year + ")"
	}
	return title
}

// search runs a Seerr search for words, keeping only kind ("" for both),
// and with a trailing year narrowing it.
func search(c *call, kind string, words []string) ([]requests.Result, error) {
	q := strings.Join(words, " ")
	if q == "" {
		return nil, errorf("search for what?")
	}
	if len(q) > maxPattern {
		return nil, errorf("that's too long to search for")
	}
	year := ""
	if n := len(words); n > 1 && len(words[n-1]) == 4 {
		if y, err := strconv.Atoi(words[n-1]); err == nil && y > 1880 && y < 2200 {
			year, q = words[n-1], strings.Join(words[:n-1], " ")
		}
	}
	res, err := c.b.m.d.Seerr.Search(c.ctx, q)
	if err != nil {
		return nil, err
	}
	out := res[:0:0]
	for _, r := range res {
		if (kind == "" || r.Type == kind) && (year == "" || r.Year == year) {
			out = append(out, r)
		}
	}
	// What's in Plex comes first, otherwise in Seerr's order.
	slices.SortStableFunc(out, func(a, b requests.Result) int { return inPlex(b) - inPlex(a) })
	return out, nil
}

// inPlex is 1 for a result Plex has, at least in part, else 0.
func inPlex(r requests.Result) int {
	if r.Plex != "" {
		return 1
	}
	return 0
}

func cmdSearch(c *call) error {
	res, err := search(c, "", c.args)
	if err != nil {
		return err
	}
	showResults(c, res)
	return nil
}

func showResults(c *call, res []requests.Result) {
	if len(res) == 0 {
		c.say(t.Search + " Nothing found.")
		return
	}
	res = res[:min(len(res), 8)]
	c.b.saveSearch(c.msg.Nick, res)
	rows := make([][]string, len(res))
	for i, r := range res {
		rows[i] = []string{t.B(strconv.Itoa(i + 1)), kindEmoji(r.Type) + " " + titleYear(r.Title, r.Year), statusWord(r.Status)}
		if r.Plex != "" {
			rows[i][2] += t.C(t.Grey, " · watch "+strconv.Itoa(i+1))
		}
	}
	c.say(t.Rule(t.Search + " Results"))
	c.list("results", "request <number> [seasons]", t.Table([]t.Col{{Right: true}, {Max: 50}, {}}, rows))
}

// cmdRequest requests a film or seasons as the caller's Seerr user.
func cmdRequest(c *call) error {
	if c.user == nil || c.user.SeerrID == 0 {
		return errorf("you aren't linked to a Seerr user; ask an admin")
	}
	if users, err := c.b.m.SeerrUsers(c.ctx); err == nil && !slices.ContainsFunc(users, func(u requests.SeerrUser) bool { return u.ID == c.user.SeerrID }) {
		return errorf("your Seerr user (%s) no longer exists; ask an admin to link you again", t.Clean(c.user.SeerrName, 40))
	}
	args := slices.Clone(c.args)
	seasons := ""
	if n := len(args); n > 1 && looksLikeSeasons(args[n-1]) {
		seasons, args = args[n-1], args[:n-1]
	}
	pick, ok, err := picked(c, args, "request")
	if err != nil {
		return err
	}
	if !ok {
		kind, args := kindArg(args)
		res, err := search(c, kind, args)
		if err != nil {
			return err
		}
		switch {
		case len(res) == 0:
			if _, err := strconv.Atoi(args[len(args)-1]); err == nil && len(args) > 1 {
				return errorf("nothing found (for a season, write s%s)", args[len(args)-1])
			}
			return errorf("nothing found")
		case len(res) == 1 || strings.EqualFold(res[0].Title, strings.Join(args, " ")) && (len(res) < 2 || !strings.EqualFold(res[1].Title, res[0].Title)):
			pick = res[0]
		default:
			c.say(t.Info + " Which one? Then " + t.B("request <number>") + suffix(seasons))
			showResults(c, res)
			return nil
		}
	}
	if pick.Type == "movie" {
		return requestMovie(c, pick)
	}
	return requestShow(c, pick, seasons)
}

func suffix(seasons string) string {
	if seasons == "" {
		return "."
	}
	return " " + seasons + "."
}

func requestMovie(c *call, r requests.Result) error {
	if r.Status == requests.StatusAvailable || r.Status == requests.StatusPartial {
		c.say(t.OK + " " + titleYear(r.Title, r.Year) + " is already available.")
		return nil
	}
	if r.Status == requests.StatusPending || r.Status == requests.StatusProcessing {
		c.say(t.Info + " " + titleYear(r.Title, r.Year) + " is already requested.")
		return nil
	}
	return submit(c, requests.NewRequest{Type: "movie", TmdbID: r.TmdbID}, t.Movie+" "+titleYear(r.Title, r.Year))
}

func requestShow(c *call, r requests.Result, seasons string) error {
	show, err := c.b.m.d.Seerr.Show(c.ctx, r.TmdbID)
	if err != nil {
		return err
	}
	var have []int
	for _, s := range show.Seasons {
		have = append(have, s.Number)
	}
	want, err := parseSeasons(seasons, have)
	if err != nil {
		return err
	}
	if want == nil {
		want = have
	}
	var ask, already []int
	for _, n := range want {
		i := slices.IndexFunc(show.Seasons, func(s requests.Season) bool { return s.Number == n })
		s := show.Seasons[i]
		if s.Status == requests.StatusAvailable || s.Status == requests.StatusProcessing || s.Status == requests.StatusPending || s.Requested {
			already = append(already, n)
		} else {
			ask = append(ask, n)
		}
	}
	name := titleYear(show.Title, show.Year)
	if len(ask) == 0 {
		c.say(t.Info + " " + name + ": " + seasonsPhrase(already) + " already available or requested.")
		return nil
	}
	label := t.TV + " " + name + " " + seasonsPhrase(ask)
	req := requests.NewRequest{Type: "tv", TmdbID: show.TmdbID, TvdbID: show.TvdbID, Seasons: ask}
	note := ""
	if len(already) > 0 {
		note = " (" + seasonsPhrase(already) + " already available or requested)"
	}
	if len(ask) > 5 {
		c.ask(fmt.Sprintf("Request %s, %d seasons?", label, len(ask)), func(ctx context.Context) error {
			cc := *c
			cc.ctx = ctx
			return submit(&cc, req, label)
		})
		return nil
	}
	if err := submit(c, req, label); err != nil {
		return err
	}
	if note != "" {
		c.say(t.C(t.Grey, note))
	}
	return nil
}

func seasonsPhrase(ns []int) string {
	if len(ns) == 1 {
		return "season " + strconv.Itoa(ns[0])
	}
	return "seasons " + seasonList(ns)
}

// submit makes the request in Seerr as the caller's Seerr user, and
// remembers who asked so they hear when it's ready.
func submit(c *call, req requests.NewRequest, label string) error {
	created, err := c.b.m.d.Seerr.Request(c.ctx, c.user.SeerrID, req)
	if err != nil {
		return err
	}
	c.b.m.requested(created.ID, c.b.id, c.user.Accounts, c.msg.Nick)
	state := t.C(t.Orange, "waiting for approval")
	if created.Status == "approved" {
		state = t.C(t.Green, "approved")
	}
	line := t.Request + " Requested " + t.B(label) + " as " + t.Clean(c.user.SeerrName, 40) + ": " + state
	if u := c.b.m.d.Seerr.PublicURL(c.ctx); u != "" {
		line += " · 🔗 " + u + "/" + req.Type + "/" + strconv.Itoa(req.TmdbID)
	}
	c.say(line)
	return nil
}

func cmdRequests(c *call) error {
	q := requests.Query{Take: 50}
	var match func(requests.Request) bool
	if len(c.args) > 0 {
		switch strings.ToLower(c.args[0]) {
		case "mine":
			if c.user == nil {
				return errorf("you aren't one of my users")
			}
			q.RequestedBy = c.user.SeerrID
		case "pending":
			q.Filter = "pending"
		case "find":
			if len(c.args) < 2 {
				return errorf("requests find <pattern>")
			}
			re, err := globRegexp(strings.Join(c.args[1:], " "))
			if err != nil {
				return err
			}
			q.Take = 100
			match = func(r requests.Request) bool { return re.MatchString(r.Title) }
		default:
			return errorf("requests [mine|pending|find <pattern>]")
		}
	}
	list, err := c.b.m.d.Seerr.Find(c.ctx, q)
	if err != nil {
		return err
	}
	var rows [][]string
	for _, r := range list {
		if match != nil && !match(r) {
			continue
		}
		name := titleYear(r.Title, r.Year)
		if len(r.Seasons) > 0 {
			name += " S" + seasonList(r.Seasons)
		}
		rows = append(rows, []string{t.C(t.Grey, "#"+strconv.Itoa(r.ID)), kindEmoji(r.Type) + " " + name, requestState(r), t.Clean(r.RequestedBy, 20)})
	}
	if len(rows) == 0 {
		c.say(t.Request + " No requests match.")
		return nil
	}
	c.say(t.Rule(t.Request + " Requests"))
	c.list("requests", "approve|decline <#id>", t.Table([]t.Col{{Right: true}, {Max: 44}, {}, {}}, rows))
	return nil
}

func requestState(r requests.Request) string {
	switch {
	case r.Media == "available":
		return t.C(t.Green, "available")
	case r.Status == "pending":
		return t.C(t.Orange, "pending")
	case r.Status == "declined" || r.Status == "failed":
		return t.C(t.Red, r.Status)
	case r.Downloading:
		return "downloading"
	case r.Media == "processing":
		return "not in Plex yet"
	case r.Media == "partial":
		return "partly available"
	}
	return r.Status
}

func decide(approve bool) func(*call) error {
	return func(c *call) error {
		if len(c.args) != 1 {
			return errorf("%s <request id>", c.cmd.Name)
		}
		id, err := strconv.Atoi(strings.TrimPrefix(c.args[0], "#"))
		if err != nil || id <= 0 {
			return errorf("%q isn't a request id (requests pending lists them)", t.Clean(c.args[0], 20))
		}
		if err := c.b.m.d.Seerr.Decide(c.ctx, id, approve); err != nil {
			return err
		}
		word := "Declined"
		if approve {
			word = "Approved"
		}
		c.say(t.OK + " " + word + " request #" + strconv.Itoa(id) + ".")
		return nil
	}
}

var (
	cmdApprove = decide(true)
	cmdDecline = decide(false)
)
