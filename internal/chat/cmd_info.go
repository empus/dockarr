package chat

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/downloads"
	t "github.com/empus/dockarr/internal/irctext"
	"github.com/empus/dockarr/internal/setup"
)

func cmdHelp(c *call) error {
	if len(c.args) > 0 {
		cmd := lookup(c.args[0])
		if cmd == nil {
			if s := suggest(c.args[0]); s != "" {
				return errorf("no command %q. Did you mean %s?", t.Clean(c.args[0], 30), s)
			}
			return errorf("no command %q", t.Clean(c.args[0], 30))
		}
		explain(c, cmd)
		return nil
	}
	var names []string
	for _, cmd := range registry {
		if permitted(cmd, c.role, c.cfg) {
			names = append(names, cmd.Name)
		}
	}
	c.say(t.Info + " " + t.B("You can use:") + " " + strings.Join(names, " "))
	c.say(t.C(t.Grey, "help <command> for how · in a channel, start with "+c.cfg.CommandChar+" or "+c.client.Nick()+": · in private, just type it"))
	return nil
}

// explain says how to use cmd: for help, and for a command given without the
// arguments it needs.
func explain(c *call, cmd *Command) {
	c.say(t.Info + " " + t.B(c.cfg.CommandChar+cmd.Name) + " " + cmd.Usage)
	c.say("   " + cmd.Summary + ".")
	var notes []string
	if cmd.Example != "" {
		notes = append(notes, "e.g. "+c.cfg.CommandChar+cmd.Example)
	}
	if len(cmd.Aliases) > 0 {
		notes = append(notes, "also "+strings.Join(cmd.Aliases, ", "))
	}
	notes = append(notes, "needs "+cmd.Role.String())
	if cmd.Private {
		notes = append(notes, "private message only")
	}
	c.say("   " + t.C(t.Grey, t.Join(notes...)))
}

func cmdVersion(c *call) error {
	d := c.b.m.d
	parts := []string{t.Info + " dockarr " + t.B(d.Version)}
	if b := d.Build; b.Commit != "" {
		commit := "commit " + b.Commit[:min(len(b.Commit), 7)]
		if strings.HasSuffix(d.Version, "-dirty") {
			commit += " with uncommitted changes"
		}
		parts = append(parts, commit)
	}
	if !d.Build.Committed.IsZero() {
		parts = append(parts, "from "+d.Build.Committed.In(d.System.Location(c.ctx)).Format("2 Jan 2006 15:04"))
	}
	parts = append(parts, runtime.Version()+" "+runtime.GOOS+"/"+runtime.GOARCH)
	if !d.Build.Started.IsZero() {
		parts = append(parts, "up "+t.Duration(time.Since(d.Build.Started)))
	}
	c.say(t.Join(parts...))
	return nil
}

func cmdWhoami(c *call) error {
	who := c.msg.Nick + "!" + c.msg.Ident + "@" + c.msg.Host
	if c.user == nil {
		c.say(t.User + " " + t.Clean(who, 120) + ": not one of my users, so you can use " +
			strings.Join(anyoneNames(c.cfg), ", ") + ".")
		if c.msg.Account == "" {
			c.say(t.C(t.Grey, "You aren't logged in to services; my users are matched by their account."))
		}
		return nil
	}
	match := "account " + strings.Join(c.user.Accounts, ", ")
	if c.msg.Account == "" {
		match = "mask " + c.user.Mask + " (not logged in, so at most operator)"
	}
	c.say(t.User + " " + t.B(c.user.Handle) + " · " + t.Join(c.role.String(), "Seerr user "+c.user.SeerrName, "matched by "+match))
	return nil
}

func anyoneNames(cfg BotConfig) []string {
	var out []string
	for _, cmd := range registry {
		if permitted(cmd, Anyone, cfg) {
			out = append(out, cmd.Name)
		}
	}
	return out
}

func cmdMore(c *call) error {
	target := c.channel
	if target == "" {
		target = c.msg.Nick
	}
	b := c.b
	b.mu.Lock()
	pg := b.pages[pageKey(target, c.msg.Nick)]
	b.mu.Unlock()
	if pg == nil || time.Now().After(pg.expires) {
		return errorf("there's nothing more to show")
	}
	size := privatePage
	if c.channel != "" {
		size = channelPage
	}
	b.mu.Lock()
	c.head = b.nextPage(pg, size)
	if pg.shown >= len(pg.items) {
		delete(b.pages, pageKey(target, c.msg.Nick))
	} else {
		pg.expires = time.Now().Add(pageTTL)
	}
	b.mu.Unlock()
	return nil
}

func cmdStatus(c *call) error {
	sys := c.b.m.d.System
	apps, err := sys.Health(c.ctx)
	if err != nil {
		return err
	}
	bad := 0
	for _, a := range apps {
		if appProblem(a) != "" {
			bad++
		}
	}
	appsPart := t.OK + " " + t.C(t.Green, fmt.Sprintf("%d apps fine", len(apps)))
	if bad > 0 {
		appsPart = t.Warn + " " + t.C(t.Orange, fmt.Sprintf("%d of %d apps need a look", bad, len(apps))) + " (health)"
	}
	snap := c.b.m.snapshot(c.ctx)
	var down, up int64
	for _, cl := range snap.Clients {
		down += cl.Down
		up += cl.Up
	}
	active := 0
	for _, d := range snap.Items {
		if d.State != downloads.Seeding && d.State != downloads.Done {
			active++
		}
	}
	dlPart := t.Download + " " + plural(active, "download") + " · ⬇ " + t.Rate(down) + " · ⬆ " + t.Rate(up)
	parts := []string{t.Status + " " + t.B("dockarr "+c.b.m.d.Version), appsPart, dlPart}
	if st, err := sys.Storage(c.ctx); err == nil && st.Share != nil {
		parts = append(parts, t.Storage+" share "+t.Pct(st.Share.Pct())+" full")
	}
	if v := sys.VPN(c.ctx); v.Container != "not deployed" {
		parts = append(parts, vpnShort(v.Container, v.Tunnel))
	}
	c.say(strings.Join(parts, t.Sep))
	return nil
}

func vpnShort(container, tunnel string) string {
	if strings.Contains(container, "unhealthy") || !strings.HasPrefix(container, "running") {
		return t.Problem + " VPN " + t.C(t.Red, "down")
	}
	return t.Shield + " VPN " + t.C(t.Green, "up")
}

// appProblem is what's wrong with an app, or "".
func appProblem(a AppHealth) string {
	switch {
	case a.Problem != "":
		return a.Problem
	case a.State == "restarting":
		return "keeps restarting"
	case a.State != "running":
		return a.State
	case a.Health == "unhealthy":
		return "unhealthy"
	}
	return ""
}

func cmdHealth(c *call) error {
	apps, err := c.b.m.d.System.Health(c.ctx)
	if err != nil {
		return err
	}
	all := len(c.args) > 0 && strings.EqualFold(c.args[0], "all")
	if len(c.args) > 0 && !all {
		a, err := findApp(apps, c.args[0])
		if err != nil {
			return err
		}
		apps = []AppHealth{a}
		all = true
	}
	var rows [][]string
	var marks []string
	problems := 0
	for _, a := range apps {
		p := appProblem(a)
		if p != "" {
			problems++
		} else if !all {
			continue
		}
		state := t.C(t.Green, "ok")
		mark := t.OK
		switch {
		case p != "":
			state, mark = t.C(t.Red, t.Clean(p, 120)), t.Problem
		case a.Health == "starting":
			state, mark = t.C(t.Orange, "starting"), t.Wait
		}
		marks = append(marks, mark)
		rows = append(rows, []string{t.B(a.Name), a.Version, state})
	}
	if problems == 0 && !all {
		c.say(t.Health + " " + t.C(t.Green, fmt.Sprintf("All %d apps are fine.", len(apps))) + t.C(t.Grey, " health all lists them"))
		return nil
	}
	c.say(t.Rule(t.Health + " Health"))
	lines := t.Table([]t.Col{{Max: 18}, {Max: 12}, {}}, rows)
	for i := range lines {
		lines[i] = marks[i] + " " + lines[i]
	}
	c.list("apps", "health <app> for one", lines)
	return nil
}

// findApp finds an app by ID or name, forgiving case.
func findApp(apps []AppHealth, name string) (AppHealth, error) {
	for _, a := range apps {
		if strings.EqualFold(a.ID, name) || strings.EqualFold(a.Name, name) {
			return a, nil
		}
	}
	var ids []string
	for _, a := range apps {
		ids = append(ids, a.ID)
	}
	slices.Sort(ids)
	return AppHealth{}, errorf("no app %q: %s", t.Clean(name, 30), strings.Join(ids, ", "))
}

func cmdStorage(c *call) error {
	st, err := c.b.m.d.System.Storage(c.ctx)
	if err != nil {
		return err
	}
	c.say(t.Rule(t.Storage + " Storage"))
	var rows [][]string
	var marks []string
	add := func(name string, used, total int64, pct float64) {
		mark, colour := t.OK, t.Green
		switch {
		case st.FullPct > 0 && pct >= float64(st.FullPct):
			mark, colour = t.Problem, t.Red
		case st.WarnPct > 0 && pct >= float64(st.WarnPct):
			mark, colour = t.Warn, t.Orange
		}
		marks = append(marks, mark)
		rows = append(rows, []string{t.B(name), t.Bar(pct/100, 10), t.C(colour, t.Pct(pct)), t.Size(used) + " of " + t.Size(total)})
	}
	if st.Share != nil {
		add("Share", st.Share.Used, st.Share.Used+st.Share.Free, st.Share.Pct())
	}
	if st.Scratch != nil {
		add("Scratch", st.Scratch.Used, st.Scratch.Used+st.Scratch.Free, st.Scratch.Pct())
	}
	lines := t.Table([]t.Col{{}, {}, {Right: true}, {}}, rows)
	for i := range lines {
		c.say(marks[i] + " " + lines[i])
	}
	var notes []string
	if st.DaysToFull != nil {
		notes = append(notes, fmt.Sprintf("share full in about %d days at this rate", *st.DaysToFull))
	}
	if st.Stuck != nil {
		notes = append(notes, t.C(t.Red, "the share stopped accepting writes "+t.Ago(*st.Stuck, time.Now())))
	}
	if st.NAS != nil {
		switch {
		case st.NAS.Error != "":
			notes = append(notes, t.Warn+" "+st.NAS.Name+": "+t.Clean(st.NAS.Error, 100))
		case st.NAS.Reading != nil:
			notes = append(notes, st.NAS.Name+" "+nasSummary(c, st))
		}
	}
	if len(notes) > 0 {
		c.say(t.C(t.Grey, t.Join(notes...)))
	}
	if len(rows) == 0 {
		c.say(t.Info + " No readings yet: the apps that use the disks aren't running.")
	}
	return nil
}

func cmdVPN(c *call) error {
	v := c.b.m.d.System.VPN(c.ctx)
	if v.Container == "not deployed" {
		c.say(t.Info + " The VPN isn't set up.")
		return nil
	}
	parts := []string{vpnShort(v.Container, v.Tunnel)}
	if v.Provider != "" {
		parts = append(parts, t.Clean(v.Provider, 60))
	}
	if v.Server != "" {
		parts = append(parts, "server "+t.Clean(v.Server, 60))
	}
	switch {
	case v.Port > 0:
		parts = append(parts, t.C(t.Green, "port forwarded"))
	case v.Forwarding != "none" && v.Forwarding != "":
		parts = append(parts, t.C(t.Orange, "no port forwarded"))
	}
	c.say(strings.Join(parts, t.Sep))
	return nil
}

// nasSummary is one line about the NAS's pools, disks and alerts.
func nasSummary(c *call, st setup.Storage) string {
	r := st.NAS.Reading
	pools, poolsOK := len(r.Pools), 0
	for _, p := range r.Pools {
		if p.State == "healthy" || p.State == "busy" {
			poolsOK++
		}
	}
	disks, disksOK := len(r.Disks), 0
	for _, d := range r.Disks {
		if d.OK {
			disksOK++
		}
	}
	parts := []string{}
	if pools > 0 {
		s := fmt.Sprintf("%d/%d pools healthy", poolsOK, pools)
		if poolsOK < pools {
			s = t.C(t.Red, s)
		}
		parts = append(parts, s)
	}
	if disks > 0 {
		s := fmt.Sprintf("%d/%d disks OK", disksOK, disks)
		if disksOK < disks {
			s = t.C(t.Red, s)
		}
		parts = append(parts, s)
	}
	critical := 0
	for _, a := range r.Alerts {
		if a.Level == "critical" || a.Level == "warning" {
			critical++
		}
	}
	if critical > 0 {
		parts = append(parts, t.C(t.Orange, plural(critical, "alert")))
	}
	return t.Join(parts...)
}
