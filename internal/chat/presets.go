package chat

import (
	_ "embed"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Preset is a known network's settings, to fill in a new bot.
type Preset struct {
	ID       string         `yaml:"id" json:"id"`
	Name     string         `yaml:"name" json:"name"`
	Servers  []ServerConfig `yaml:"servers" json:"servers"`
	SASL     bool           `yaml:"sasl" json:"sasl" doc:"The network supports SASL"`
	Services string         `yaml:"services" json:"services" enum:"none,nickserv,x,q"`
	// Login and Regain are raw lines: logging in without SASL, and getting
	// the nick back. {user}, {password} and {nick} are filled in.
	Login    string `yaml:"login" json:"login,omitempty"`
	Regain   string `yaml:"regain" json:"regain,omitempty"`
	Accounts string `yaml:"accounts" json:"accounts" doc:"What to expect of account tracking there"`
	Notes    string `yaml:"notes" json:"notes,omitempty"`
}

//go:embed networks.yaml
var networksYAML []byte

var presets = func() []Preset {
	var out []Preset
	if err := yaml.Unmarshal(networksYAML, &out); err != nil {
		panic(fmt.Sprintf("chat: networks.yaml: %v", err))
	}
	return out
}()

// Presets lists the known networks.
func Presets() []Preset { return presets }

// servicesFor is how a bot logs in to services and regains its nick: its
// network's preset, or the usual commands for its services type.
func servicesFor(c BotConfig) Preset {
	for _, p := range presets {
		if p.ID == c.Network && p.Services == c.Services {
			return p
		}
	}
	switch strings.ToLower(c.Services) {
	case "nickserv":
		return Preset{Services: "nickserv", Login: "PRIVMSG NickServ :IDENTIFY {user} {password}", Regain: "PRIVMSG NickServ :REGAIN {nick}"}
	case "x":
		return Preset{Services: "x", Login: "PRIVMSG X@channels.undernet.org :LOGIN {user} {password}"}
	case "q":
		return Preset{Services: "q", Login: "PRIVMSG Q@CServe.quakenet.org :AUTH {user} {password}"}
	}
	return Preset{Services: "none"}
}
