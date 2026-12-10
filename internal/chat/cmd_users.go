package chat

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	t "github.com/empus/dockarr/internal/irctext"
	"github.com/empus/dockarr/internal/requests"
)

// cmdUser manages the bot's users from IRC. Callers manage only roles
// below their own, and owners are made in the web UI only.
func cmdUser(c *call) error {
	sub, args := strings.ToLower(c.args[0]), c.args[1:]
	switch sub {
	case "list", "ls":
		return userList(c, nil)
	case "find":
		if len(args) != 1 {
			return errorf("user find <pattern>")
		}
		re, err := globRegexp(args[0])
		if err != nil {
			return err
		}
		return userList(c, func(u BotUser) bool {
			return re.MatchString(u.Handle) || slices.ContainsFunc(u.Accounts, re.MatchString) || re.MatchString(u.SeerrName)
		})
	case "info":
		if len(args) != 1 {
			return errorf("user info <handle>")
		}
		u, err := c.b.userByHandle(args[0])
		if err != nil {
			return err
		}
		userInfo(c, u)
		return nil
	case "add":
		return userAdd(c, args)
	case "del", "rm", "remove":
		if len(args) != 1 {
			return errorf("user del <handle>")
		}
		u, err := c.b.userByHandle(args[0])
		if err != nil {
			return err
		}
		if err := c.canManage(u.Role, ""); err != nil {
			return err
		}
		c.ask(fmt.Sprintf("Remove %s (%s)?", u.Handle, u.Role), func(ctx context.Context) error {
			return c.b.m.DeleteUser(ctx, c.b.id, u.ID)
		})
		return nil
	case "role":
		if len(args) != 2 {
			return errorf("user role <handle> <user|operator|admin>")
		}
		u, err := c.b.userByHandle(args[0])
		if err != nil {
			return err
		}
		if err := c.canManage(u.Role, args[1]); err != nil {
			return err
		}
		u.Role = strings.ToLower(args[1])
		if _, err := c.b.m.UpdateUser(c.ctx, c.b.id, u.ID, u.Handle, u.UserData); err != nil {
			return err
		}
		c.say(t.OK + " " + t.B(u.Handle) + " is now " + u.Role + ".")
		return nil
	}
	return errorf("user add|del|role|list|info|find")
}

// userInfo shows one user as aligned rows of label and value, leaving out
// what isn't set.
func userInfo(c *call, u BotUser) {
	seerr := t.Clean(u.SeerrName, 40)
	if users, err := c.b.m.SeerrUsers(c.ctx); err == nil && !slices.ContainsFunc(users, func(s requests.SeerrUser) bool { return s.ID == u.SeerrID }) {
		seerr += " " + t.C(t.Red, "(no longer in Seerr: link another with seerr "+u.Handle+")")
	}
	rows := [][]string{{"Role", t.B(u.Role)}, {"Seerr user", seerr}}
	for _, f := range []struct{ label, value string }{
		{"Accounts", strings.Join(u.Accounts, ", ")},
		{"Mask", u.Mask},
		{"Auto-op in", strings.Join(u.AutoOp, " ")},
		{"Auto-voice in", strings.Join(u.AutoVoice, " ")},
	} {
		if f.value != "" {
			rows = append(rows, []string{f.label, t.Clean(f.value, 200)})
		}
	}
	for _, r := range rows {
		r[0] = t.C(t.Grey, r[0])
	}
	c.say(t.Rule(t.User + " " + t.Clean(u.Handle, 40)))
	for _, line := range t.Table([]t.Col{{}, {}}, rows) {
		c.say(line)
	}
}

// canManage checks the caller may change a user with role from (and give
// them role to, when set): both must be below the caller's own, and owner
// is never given from IRC.
func (c *call) canManage(from, to string) error {
	cur, _ := ParseRole(from)
	if cur >= c.role {
		return errorf("you can only manage users below %s", c.role)
	}
	if to == "" {
		return nil
	}
	r, ok := ParseRole(to)
	switch {
	case !ok:
		return errorf("roles are user, operator, admin")
	case r == RoleOwner:
		return errorf("owners are added in dockarr's web UI only")
	case r >= c.role:
		return errorf("you can only give roles below %s", c.role)
	}
	return nil
}

func userList(c *call, keep func(BotUser) bool) error {
	c.b.mu.Lock()
	users := slices.Clone(c.b.users)
	c.b.mu.Unlock()
	var rows [][]string
	for _, u := range users {
		if keep != nil && !keep(u) {
			continue
		}
		match := strings.Join(u.Accounts, ",")
		if match == "" {
			match = u.Mask
		}
		rows = append(rows, []string{t.B(u.Handle), u.Role, t.Clean(match, 40), t.Clean(u.SeerrName, 30)})
	}
	if len(rows) == 0 {
		c.say(t.User + " No users match.")
		return nil
	}
	c.say(t.Rule(t.User + " Users"))
	c.list("users", "user info <handle>", t.Table([]t.Col{{}, {}, {}, {}}, rows))
	return nil
}

// userAdd is "user add <nick|account> <role> <seerr user…>": a nick in the
// bot's channels is looked up for their account; anything else is taken as
// the account name.
func userAdd(c *call, args []string) error {
	if len(args) < 3 {
		return errorf("user add <nick|account> <role> <seerr user> — every user needs a Seerr user")
	}
	who, role, seerrQ := args[0], strings.ToLower(args[1]), strings.Join(args[2:], " ")
	if err := c.canManage("anyone", role); err != nil {
		return err
	}
	account := who
	if c.client.Online(who) {
		a, ok := c.client.LookupAccount(c.ctx, who)
		switch {
		case !ok:
			return errorf("I couldn't find out %s's account; try again", who)
		case a == "":
			return errorf("%s isn't logged in to services, so I can't tell their account", who)
		}
		account = a
	}
	su, err := c.b.m.findSeerrUser(c.ctx, seerrQ)
	if err != nil {
		return err
	}
	handle := account
	if !ValidHandle(handle) {
		handle = who
	}
	u, err := c.b.m.CreateUser(c.ctx, c.b.id, handle, UserData{Accounts: []string{account}, Role: role, SeerrID: su.ID})
	var ie *InputError
	if errors.As(err, &ie) {
		return errorf("%s", ie.Message)
	} else if err != nil {
		return err
	}
	c.say(fmt.Sprintf("%s Added %s (account %s) as %s, requesting as Seerr user %s.", t.OK, t.B(u.Handle), account, role, su.DisplayName))
	return nil
}

func cmdSeerr(c *call) error {
	if len(c.args) < 2 {
		return errorf("seerr <handle> <seerr user>")
	}
	u, err := c.b.userByHandle(c.args[0])
	if err != nil {
		return err
	}
	if err := c.canManage(u.Role, ""); err != nil && !strings.EqualFold(u.Handle, c.user.Handle) {
		return err
	}
	su, err := c.b.m.findSeerrUser(c.ctx, strings.Join(c.args[1:], " "))
	if err != nil {
		return err
	}
	u.SeerrID = su.ID
	if _, err := c.b.m.UpdateUser(c.ctx, c.b.id, u.ID, u.Handle, u.UserData); err != nil {
		return err
	}
	c.say(t.OK + " " + t.B(u.Handle) + " now requests as Seerr user " + su.DisplayName + ".")
	return nil
}

// userByHandle finds a user, case-insensitively.
func (b *bot) userByHandle(h string) (BotUser, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, u := range b.users {
		if strings.EqualFold(u.Handle, h) {
			return u, nil
		}
	}
	return BotUser{}, errorf("no user %q (user list)", t.Clean(h, 32))
}
