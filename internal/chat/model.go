// Package chat runs dockarr's IRC bots: each one's connection (through the
// irc package), its users and their roles, the commands people send it, and
// the alerts it posts to its channels. Bots, users and an audit log of
// state-changing commands are kept through store.Store; their secrets are
// sealed with secrets.Box.
package chat

import (
	"fmt"
	"net"
	"regexp"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/irc"
	"github.com/empus/dockarr/internal/notify"
)

// Role is what a bot user may do, from least to most.
type Role int

const (
	Anyone Role = iota // not one of the bot's users
	RoleUser
	RoleOperator
	RoleAdmin
	RoleOwner
)

var roleNames = []string{"anyone", "user", "operator", "admin", "owner"}

func (r Role) String() string { return roleNames[r] }

// ParseRole reads a role's name.
func ParseRole(s string) (Role, bool) {
	i := slices.Index(roleNames, strings.ToLower(s))
	return Role(max(i, 0)), i > 0
}

// Alert categories, for routing alerts to channels.
const (
	CatApps      = "apps"                // an app stopped working, or works again
	CatVPN       = notify.TopicVPN       // the VPN
	CatStorage   = notify.TopicStorage   // the share, scratch disk and NAS
	CatBackups   = notify.TopicBackups   // a backup failed
	CatRepairs   = "repairs"             // self-heal fixed something
	CatUpdates   = "updates"             // new versions of apps
	CatDownloads = notify.TopicDownloads // downloads held for a manual import
	CatImports   = "imports"             // finished imports
	CatRequests  = "requests"            // new requests waiting for approval
	CatAvailable = "available"           // a request is ready to watch
)

// Categories lists every alert category, in the order the UI shows them.
var Categories = []string{CatApps, CatVPN, CatStorage, CatBackups, CatRepairs, CatUpdates, CatDownloads, CatImports, CatRequests, CatAvailable}

// Presets of categories for a channel.
var (
	OpsAlerts   = []string{CatApps, CatVPN, CatStorage, CatBackups, CatRepairs, CatUpdates, CatDownloads, CatRequests}
	MediaAlerts = []string{CatImports, CatAvailable}
)

// Channel command policies.
const (
	PolicyNone = "none" // no commands in this channel
	PolicyRead = "read" // only commands that change nothing
	PolicyAll  = "all"
)

// BotConfig is a bot's settings, kept as JSON. Secrets (passwords, keys)
// are kept apart, sealed; see SecretNames.
type BotConfig struct {
	Network      string          `json:"network" doc:"Network preset ID, or custom"`
	Servers      []ServerConfig  `json:"servers" minItems:"1" maxItems:"20"`
	Nick         string          `json:"nick" maxLength:"30"`
	AltNick      string          `json:"altNick,omitempty" maxLength:"30"`
	Ident        string          `json:"ident" maxLength:"20"`
	Realname     string          `json:"realname" maxLength:"100"`
	Fingerprint  string          `json:"fingerprint,omitempty" doc:"SHA-256 of a self-signed server's certificate; verified instead of the usual checks"`
	ClientCert   string          `json:"clientCert,omitempty" doc:"PEM client certificate, for CertFP or SASL EXTERNAL (its key is a secret)"`
	SASL         string          `json:"sasl" enum:"none,plain,external"`
	SASLUser     string          `json:"saslUser,omitempty" maxLength:"100"`
	Services     string          `json:"services" enum:"none,nickserv,x,q" doc:"How to log in to services without SASL, and how to get the nick back"`
	ServicesUser string          `json:"servicesUser,omitempty" maxLength:"100"`
	OnConnect    []string        `json:"onConnect" maxItems:"20" doc:"Raw lines sent once connected; {password} is the services password, {nick} the bot's nick"`
	Channels     []ChannelConfig `json:"channels" maxItems:"50"`
	CommandChar  string          `json:"commandChar" minLength:"1" maxLength:"3"`
	AnyoneMay    []string        `json:"anyoneMay" maxItems:"20" doc:"Commands people who aren't the bot's users may run"`
	FloodBurst   int             `json:"floodBurst" minimum:"1" maximum:"20" doc:"Lines the bot may send at once"`
	FloodEvery   float64         `json:"floodEvery" minimum:"0.5" maximum:"10" doc:"Seconds per line after that"`
	ConnectVia   string          `json:"connectVia" enum:"direct,gluetun,socks5"`
	SOCKSAddr    string          `json:"socksAddr,omitempty" doc:"host:port of the SOCKS5 proxy"`
	SOCKSUser    string          `json:"socksUser,omitempty" maxLength:"255"`
	Quit         string          `json:"quit" maxLength:"200"`
	CTCPVersion  string          `json:"ctcpVersion" maxLength:"100"`
	Highlight    []string        `json:"highlight" maxItems:"10" doc:"Nicks to mention in a channel when there's a problem"`
}

// ServerConfig is one server. Its password is the secret "pass:host:port".
type ServerConfig struct {
	Host string `json:"host" maxLength:"255"`
	Port int    `json:"port" minimum:"1" maximum:"65535"`
	TLS  bool   `json:"tls"`
}

// ChannelConfig is one channel. Its key is the secret "key:#name".
type ChannelConfig struct {
	Name        string   `json:"name" maxLength:"50"`
	InviteCmd   string   `json:"inviteCmd,omitempty" maxLength:"300" doc:"Raw line sent when the channel is invite only"`
	UnbanCmd    string   `json:"unbanCmd,omitempty" maxLength:"300" doc:"Raw line sent when the bot is banned"`
	Alerts      []string `json:"alerts" doc:"Alert categories posted here"`
	Commands    string   `json:"commands" enum:"none,read,all"`
	Format      string   `json:"format" enum:"auto,on,off" doc:"Bold and colour: auto turns them off when the channel blocks colour (+c)"`
	Emoji       bool     `json:"emoji"`
	CommandChar string   `json:"commandChar,omitempty" maxLength:"3" doc:"Overrides the bot's command character here"`
	LongToPM    bool     `json:"longToPm" doc:"Send replies longer than a channel allows privately instead"`
}

// Secret names. Servers' passwords and channels' keys are named after them.
const (
	SecretSASL      = "sasl"
	SecretServices  = "services"
	SecretClientKey = "clientKey"
	SecretSOCKS     = "socks"
)

// ServerSecret and ChannelSecret name a server's password and a channel's key.
func ServerSecret(s ServerConfig) string {
	return fmt.Sprintf("pass:%s:%d", strings.ToLower(s.Host), s.Port)
}
func ChannelSecret(name string) string { return "key:" + strings.ToLower(name) }

// DefaultConfig is a new bot's settings.
func DefaultConfig() BotConfig {
	return BotConfig{Network: "custom", Nick: "dockarr", Ident: "dockarr", Realname: "dockarr media bot", SASL: "none",
		Services: "none", OnConnect: []string{}, Channels: []ChannelConfig{}, CommandChar: "!",
		AnyoneMay: []string{"help", "version"}, FloodBurst: 5, FloodEvery: 2, ConnectVia: "direct",
		Quit: "dockarr is restarting", CTCPVersion: "dockarr", Highlight: []string{}}
}

var (
	nickRe    = regexp.MustCompile(`^[A-Za-z\[\]\\^_{|}` + "`" + `][A-Za-z0-9\[\]\\^_{|}` + "`" + `-]*$`)
	identRe   = regexp.MustCompile(`^[A-Za-z0-9_.~-]+$`)
	hostRe    = regexp.MustCompile(`^[A-Za-z0-9.:_-]+$`)
	channelRe = regexp.MustCompile(`^[#&!+][^\s,\x07\x00]+$`)
)

// singleLine reports whether s is safe as one raw IRC line.
func singleLine(s string) bool { return !strings.ContainsAny(s, "\r\n\x00") }

// Validate checks a configuration from the API.
func (c *BotConfig) Validate() error {
	if len(c.Servers) == 0 {
		return fmt.Errorf("add at least one server")
	}
	for _, s := range c.Servers {
		if !hostRe.MatchString(s.Host) {
			return fmt.Errorf("server %q isn't a host name or address", s.Host)
		}
	}
	for _, n := range []string{c.Nick, c.AltNick} {
		if n != "" && !nickRe.MatchString(n) {
			return fmt.Errorf("%q isn't a valid nick", n)
		}
	}
	if c.Nick == "" {
		return fmt.Errorf("set a nick")
	}
	if !identRe.MatchString(c.Ident) {
		return fmt.Errorf("the ident may only have letters, digits and . _ - ~")
	}
	if c.Realname == "" || !singleLine(c.Realname) || !singleLine(c.Quit) || !singleLine(c.CTCPVersion) {
		return fmt.Errorf("set a real name, on one line")
	}
	if strings.ContainsAny(c.CTCPVersion, "\x01") {
		return fmt.Errorf("the CTCP version can't contain \\x01")
	}
	if c.SASL != "none" && c.SASL != "plain" && c.SASL != "external" {
		return fmt.Errorf("unknown SASL mechanism %q", c.SASL)
	}
	if c.SASL == "external" && c.ClientCert == "" {
		return fmt.Errorf("SASL EXTERNAL needs a client certificate")
	}
	if c.SASL == "plain" && c.SASLUser == "" {
		return fmt.Errorf("SASL PLAIN needs an account name")
	}
	if c.Fingerprint != "" && irc.NormalizeFingerprint(c.Fingerprint) == "" {
		return fmt.Errorf("the certificate fingerprint must be a SHA-256 hash (64 hex digits)")
	}
	for _, l := range c.OnConnect {
		if !singleLine(l) || strings.TrimSpace(l) == "" {
			return fmt.Errorf("each on-connect command must be one non-empty line")
		}
	}
	if strings.TrimSpace(c.CommandChar) == "" || strings.ContainsAny(c.CommandChar, " \r\n") {
		return fmt.Errorf("set a command character")
	}
	seen := map[string]bool{}
	for _, ch := range c.Channels {
		if !channelRe.MatchString(ch.Name) {
			return fmt.Errorf("%q isn't a channel name (start it with #)", ch.Name)
		}
		if seen[strings.ToLower(ch.Name)] {
			return fmt.Errorf("%s is listed twice", ch.Name)
		}
		seen[strings.ToLower(ch.Name)] = true
		if !singleLine(ch.InviteCmd) || !singleLine(ch.UnbanCmd) || strings.ContainsAny(ch.CommandChar, " \r\n") {
			return fmt.Errorf("%s: its commands must be single lines", ch.Name)
		}
		for _, a := range ch.Alerts {
			if !slices.Contains(Categories, a) {
				return fmt.Errorf("%s: unknown alert category %q", ch.Name, a)
			}
		}
	}
	switch c.ConnectVia {
	case "direct", "gluetun":
	case "socks5":
		if _, _, err := net.SplitHostPort(c.SOCKSAddr); err != nil {
			return fmt.Errorf("set the SOCKS5 proxy as host:port")
		}
	default:
		return fmt.Errorf("unknown connection route %q", c.ConnectVia)
	}
	for _, n := range c.Highlight {
		if !nickRe.MatchString(n) {
			return fmt.Errorf("%q isn't a valid nick to highlight", n)
		}
	}
	return nil
}

// UserData is a bot user's details, kept as JSON.
type UserData struct {
	Accounts  []string `json:"accounts" maxItems:"10" doc:"Services accounts on the bot's network"`
	Mask      string   `json:"mask,omitempty" maxLength:"200" doc:"nick!ident@host pattern, for networks without services; never grants admin or owner"`
	Role      string   `json:"role" enum:"user,operator,admin,owner"`
	SeerrID   int      `json:"seerrId" minimum:"1" doc:"The Seerr user requests are made as"`
	SeerrName string   `json:"seerrName,omitempty"`
	AutoOp    []string `json:"autoOp" doc:"Channels where the bot ops them"`
	AutoVoice []string `json:"autoVoice" doc:"Channels where the bot voices them"`
}

var accountRe = regexp.MustCompile(`^[^\s*!@,]{1,64}$`)

// Validate checks a user's details from the API or a command.
func (u *UserData) Validate() error {
	if len(u.Accounts) == 0 && u.Mask == "" {
		return fmt.Errorf("give an account (or, on networks without services, a mask)")
	}
	for _, a := range u.Accounts {
		if !accountRe.MatchString(a) {
			return fmt.Errorf("%q isn't an account name", a)
		}
	}
	if u.Mask != "" && (!strings.Contains(u.Mask, "!") || !strings.Contains(u.Mask, "@") || strings.ContainsAny(u.Mask, " \r\n")) {
		return fmt.Errorf("a mask looks like nick!ident@host, with * and ? as wildcards")
	}
	role, ok := ParseRole(u.Role)
	if !ok {
		return fmt.Errorf("unknown role %q", u.Role)
	}
	if u.Mask != "" && len(u.Accounts) == 0 && role >= RoleAdmin {
		return fmt.Errorf("admins and owners must be matched by account, not by mask")
	}
	if u.SeerrID <= 0 {
		return fmt.Errorf("link a Seerr user")
	}
	return nil
}

var handleRe = regexp.MustCompile(`^[A-Za-z0-9_\-\[\]\\^{}|` + "`" + `.]{1,32}$`)

// ValidHandle reports whether s can name a bot user.
func ValidHandle(s string) bool { return handleRe.MatchString(s) }
