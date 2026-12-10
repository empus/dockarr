package chat

import (
	"slices"
	"strings"
)

// Command is one thing people can ask a bot. The registry is the single
// source for help, the permission table in the UI and the command list in
// docs/reference.md (a test keeps the docs in step).
type Command struct {
	Name    string
	Aliases []string
	Usage   string // arguments, e.g. "<app>"
	Example string
	Summary string
	Role    Role
	Private bool // only in a private message
	Changes bool // changes something: not in read-only channels, and audited
	run     func(*call) error
}

// CommandInfo is a command as the API lists it.
type CommandInfo struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
	Usage   string   `json:"usage"`
	Example string   `json:"example"`
	Summary string   `json:"summary"`
	Role    string   `json:"role" enum:"anyone,user,operator,admin,owner"`
	Private bool     `json:"private" doc:"Only in a private message"`
	Changes bool     `json:"changes" doc:"Changes something, so it's not allowed in read-only channels"`
}

var registry []*Command

func init() {
	registry = []*Command{
		{Name: "help", Usage: "[command]", Example: "help downloads", Summary: "What you can ask, or how to use one command", Role: Anyone, run: cmdHelp},
		{Name: "version", Summary: "dockarr's version, build and uptime", Role: Anyone, run: cmdVersion},
		{Name: "whoami", Summary: "Who the bot thinks you are, your role and Seerr user", Role: Anyone, run: cmdWhoami},
		{Name: "more", Summary: "The next page of the last long reply", Role: Anyone, run: cmdMore},
		{Name: "status", Aliases: []string{"st"}, Summary: "A summary of the stack: apps, downloads, storage, VPN", Role: RoleUser, run: cmdStatus},
		{Name: "health", Aliases: []string{"h"}, Usage: "[app|all]", Example: "health sonarr", Summary: "Apps with problems, every app, or one app", Role: RoleUser, run: cmdHealth},
		{Name: "downloads", Aliases: []string{"dl"}, Usage: "[list [state]|find <pattern>|show <id>] [key:value…]", Example: "downloads find dune* state:stalled",
			Summary: "A summary of the downloads; list, search (with * and ?) or show them", Role: RoleUser, run: cmdDownloads},
		{Name: "storage", Summary: "How full the share and scratch disk are, and the NAS's health", Role: RoleUser, run: cmdStorage},
		{Name: "search", Usage: "<title> [year] | tmdb:<id> | tvdb:<id> | imdb:<id>", Example: "search severance", Summary: "Find a film or show to request or watch, what's in Plex first", Role: RoleUser, run: cmdSearch},
		{Name: "watch", Aliases: []string{"play", "plex"}, Usage: "<number from search|movie|tv> [title] [year]", Example: "watch finding nemo", Summary: "A link to play a film or show in Plex", Role: RoleUser, run: cmdWatch},
		{Name: "request", Aliases: []string{"req"}, Usage: "<number from search|movie|tv> [title] [seasons]", Example: "request tv severance s1-2",
			Summary: "Request a film, or a show's seasons (s1, 1-3, s1,3,5, all, latest), as your Seerr user", Role: RoleUser, Changes: true, run: cmdRequest},
		{Name: "requests", Usage: "[mine|pending|find <pattern>]", Example: "requests mine", Summary: "Recent requests, yours, the pending ones, or a search", Role: RoleUser, run: cmdRequests},
		{Name: "upcoming", Usage: "[days]", Example: "upcoming 3", Summary: "Episodes airing soon", Role: RoleUser, run: cmdUpcoming},
		{Name: "recent", Summary: "What was added to Plex lately", Role: RoleUser, run: cmdRecent},
		{Name: "approve", Usage: "<request id>", Example: "approve 42", Summary: "Approve a pending request", Role: RoleOperator, Changes: true, run: cmdApprove},
		{Name: "decline", Usage: "<request id>", Example: "decline 42", Summary: "Decline a pending request", Role: RoleOperator, Changes: true, run: cmdDecline},
		{Name: "vpn", Summary: "Whether the VPN is up and its port forwarded (never its address)", Role: RoleOperator, run: cmdVPN},
		{Name: "streams", Summary: "Who's watching what on Plex", Role: RoleOperator, run: cmdStreams},
		{Name: "restart", Usage: "<app>", Example: "restart sonarr", Summary: "Restart one of the stack's apps", Role: RoleOperator, Changes: true, run: cmdRestart},
		{Name: "recheck", Summary: "Run the self-heal checks now", Role: RoleOperator, Changes: true, run: cmdRecheck},
		{Name: "voice", Usage: "[#channel] [nick]", Example: "voice Alice", Summary: "Give voice", Role: RoleOperator, Changes: true, run: modeCmd("+v")},
		{Name: "devoice", Usage: "[#channel] [nick]", Summary: "Take voice", Role: RoleOperator, Changes: true, run: modeCmd("-v")},
		{Name: "invite", Usage: "[#channel] <nick>", Example: "invite #media Alice", Summary: "Invite someone", Role: RoleOperator, Changes: true, run: cmdInvite},
		{Name: "kick", Usage: "[#channel] <nick> [reason]", Example: "kick Mallory spamming", Summary: "Kick someone", Role: RoleOperator, Changes: true, run: cmdKick},
		{Name: "topic", Usage: "[#channel] <topic>", Summary: "Set the topic", Role: RoleOperator, Changes: true, run: cmdTopic},
		{Name: "op", Usage: "[#channel] [nick]", Summary: "Give op", Role: RoleAdmin, Changes: true, run: modeCmd("+o")},
		{Name: "deop", Usage: "[#channel] [nick]", Summary: "Take op", Role: RoleAdmin, Changes: true, run: modeCmd("-o")},
		{Name: "ban", Usage: "[#channel] <nick|mask>", Example: "ban Mallory", Summary: "Ban by account where the server allows, else by host", Role: RoleAdmin, Changes: true, run: cmdBan(false)},
		{Name: "kickban", Aliases: []string{"kb"}, Usage: "[#channel] <nick> [reason]", Summary: "Ban, then kick", Role: RoleAdmin, Changes: true, run: cmdBan(true)},
		{Name: "unban", Usage: "[#channel] <mask>", Summary: "Remove a ban", Role: RoleAdmin, Changes: true, run: cmdUnban},
		{Name: "say", Usage: "<#channel> <text>", Example: "say #media Back soon", Summary: "Say something as the bot", Role: RoleAdmin, Private: true, Changes: true, run: cmdSay(false)},
		{Name: "act", Usage: "<#channel> <text>", Summary: "Do an action (/me) as the bot", Role: RoleAdmin, Private: true, Changes: true, run: cmdSay(true)},
		{Name: "jump", Usage: "[server]", Example: "jump irc.libera.chat", Summary: "Reconnect to another of the bot's servers", Role: RoleAdmin, Changes: true, run: cmdJump},
		{Name: "reconnect", Summary: "Reconnect to the same server", Role: RoleAdmin, Changes: true, run: cmdReconnect},
		{Name: "user", Usage: "add <nick|account> <role> <seerr user> | del <handle> | role <handle> <role> | list | info <handle> | find <pattern>",
			Example: "user add Alice user alice@example.com", Summary: "Manage the bot's users (roles below your own)", Role: RoleAdmin, Changes: true, run: cmdUser},
		{Name: "seerr", Usage: "<handle> <seerr user>", Example: "seerr alice alice@example.com", Summary: "Link a user to another Seerr user", Role: RoleAdmin, Changes: true, run: cmdSeerr},
	}
}

// lookup finds a command by name or alias.
func lookup(name string) *Command {
	name = strings.ToLower(name)
	for _, c := range registry {
		if c.Name == name || slices.Contains(c.Aliases, name) {
			return c
		}
	}
	return nil
}

// Commands lists every command.
func Commands() []CommandInfo {
	out := make([]CommandInfo, len(registry))
	for i, c := range registry {
		out[i] = CommandInfo{Name: c.Name, Aliases: c.Aliases, Usage: c.Usage, Example: c.Example, Summary: c.Summary,
			Role: c.Role.String(), Private: c.Private, Changes: c.Changes}
		if out[i].Aliases == nil {
			out[i].Aliases = []string{}
		}
	}
	return out
}

// suggest is the command closest to a mistyped name, or "".
func suggest(name string) string {
	best, bestD := "", 3
	for _, c := range registry {
		for _, n := range append([]string{c.Name}, c.Aliases...) {
			if d := distance(strings.ToLower(name), n); d < bestD && len(n) > 2 {
				best, bestD = c.Name, d
			}
		}
	}
	return best
}

// distance is the Levenshtein distance between a and b.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}
