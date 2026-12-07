// Package nas reads a NAS's health through its own API: its pools, disks,
// system and, where it has them, its own alerts. It only ever reads.
//
// Each kind of NAS is a Provider in its own file; they all fill in the same
// Reading, leaving out what that NAS doesn't report.
package nas

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Kinds of NAS, as the nas_type setting names them.
const (
	UniFi    = "unifi"
	TrueNAS  = "truenas"
	Unraid   = "unraid"
	Synology = "synology"
	None     = "none"
)

var (
	// ErrAuth means the NAS refused the credentials. dockarr doesn't retry
	// them until they change, since failed logins lock accounts.
	ErrAuth = errors.New("refused the credentials")
	// ErrUnavailable means the NAS answered, but not with its API: it's
	// starting, updating or restarting.
	ErrUnavailable = errors.New("is starting or updating")
)

// Config is how to reach a NAS.
type Config struct {
	Kind          string
	URL           string // https://host[:port]
	APIKey        string
	Username      string // TrueNAS: the user the API key belongs to; Synology: the user to sign in as
	Password      string // Synology
	SkipTLSVerify bool
}

// Ready says whether cfg has what its kind of NAS needs to be read.
func (c Config) Ready() bool {
	if c.URL == "" {
		return false
	}
	switch c.Kind {
	case UniFi, TrueNAS, Unraid:
		return c.APIKey != ""
	case Synology:
		return c.Username != "" && c.Password != ""
	}
	return false
}

// Every is how often to read a kind of NAS. A Synology is read every 15
// minutes, like Home Assistant does, so its disks can sleep in between.
func Every(kind string) time.Duration {
	if kind == Synology {
		return 15 * time.Minute
	}
	return time.Minute
}

// Pool states, from best to worst.
const (
	Healthy  = "healthy"  // working, with its redundancy
	Busy     = "busy"     // working on something routine: a scrub, a sync, an expansion
	Degraded = "degraded" // working without full redundancy, or repairing it
	Failed   = "failed"   // not working, or its data is at risk
)

// Reading is a NAS's state at one moment. Pointers and empty values are
// what the NAS doesn't report.
type Reading struct {
	System System  `json:"system"`
	Pools  []Pool  `json:"pools"`
	Disks  []Disk  `json:"disks"`
	Alerts []Alert `json:"alerts" doc:"The NAS's own alerts; empty when it has none, or can't give them"`
	// AlertsSupported is false for a NAS whose alerts dockarr can't read.
	AlertsSupported bool `json:"alertsSupported"`
}

// System is the NAS itself.
type System struct {
	Name     string     `json:"name"`
	Model    string     `json:"model"`
	Version  string     `json:"version" doc:"Its OS and storage app versions"`
	CPUPct   *float64   `json:"cpuPct,omitempty"`
	CPUTemp  *float64   `json:"cpuTemp,omitempty" doc:"°C"`
	MemTotal *int64     `json:"memTotal,omitempty" doc:"Bytes"`
	MemUsed  *int64     `json:"memUsed,omitempty" doc:"Bytes"`
	NetRx    *float64   `json:"netRx,omitempty" doc:"Bytes per second"`
	NetTx    *float64   `json:"netTx,omitempty" doc:"Bytes per second"`
	Started  *time.Time `json:"started,omitempty"`
}

// Pool is a storage pool (a RAID set, ZFS pool, Unraid array or volume).
type Pool struct {
	Name     string `json:"name"`
	Level    string `json:"level,omitempty" doc:"RAID level, e.g. raid1"`
	State    string `json:"state" enum:"healthy,busy,degraded,failed"`
	Status   string `json:"status" doc:"What the NAS says, for people"`
	Progress *int   `json:"progress,omitempty" doc:"Of the running operation, 0–100"`
	Total    int64  `json:"total" doc:"Bytes"`
	Used     int64  `json:"used" doc:"Bytes"`
	// ScrubScheduled is false when the NAS never checks the pool's data.
	ScrubScheduled *bool  `json:"scrubScheduled,omitempty"`
	LastScrub      string `json:"lastScrub,omitempty" doc:"The last scrub's result, when it found something"`
}

// Disk is a drive in the NAS.
type Disk struct {
	Slot          string   `json:"slot"`
	Model         string   `json:"model"`
	Pool          string   `json:"pool,omitempty"`
	Size          int64    `json:"size" doc:"Bytes"`
	OK            bool     `json:"ok" doc:"The NAS reports it healthy"`
	Status        string   `json:"status" doc:"What the NAS says, for people"`
	Temp          *int     `json:"temp,omitempty" doc:"°C"`
	PowerOnHours  *int     `json:"powerOnHours,omitempty"`
	BadSectors    *int64   `json:"badSectors,omitempty"`
	Uncorrectable *int64   `json:"uncorrectable,omitempty"`
	Health        *int     `json:"health,omitempty" doc:"The NAS's score, 1 (worst) to 5"`
	Risks         []string `json:"risks"`
}

// Alert is one of the NAS's own alerts.
type Alert struct {
	Level   string    `json:"level" enum:"info,warning,critical"`
	Message string    `json:"message"`
	Time    time.Time `json:"time"`
}

// Provider reads one kind of NAS.
type Provider interface {
	Read(ctx context.Context) (Reading, error)
}

// New returns the provider for cfg.Kind.
func New(cfg Config) (Provider, error) {
	u, err := BaseURL(cfg.URL)
	if err != nil {
		return nil, err
	}
	c := newClient(u, cfg.SkipTLSVerify)
	switch cfg.Kind {
	case UniFi:
		if cfg.APIKey == "" {
			return nil, errors.New("enter the NAS's API key")
		}
		return &unifi{c: c, key: cfg.APIKey}, nil
	case TrueNAS:
		if cfg.APIKey == "" {
			return nil, errors.New("enter the NAS's API key")
		}
		if u.Scheme != "https" {
			return nil, errors.New("TrueNAS revokes an API key sent without HTTPS: use an https:// address")
		}
		return &truenas{c: c, username: cfg.Username, key: cfg.APIKey}, nil
	case Unraid:
		if cfg.APIKey == "" {
			return nil, errors.New("enter the NAS's API key")
		}
		return &unraid{c: c, key: cfg.APIKey}, nil
	case Synology:
		if cfg.Username == "" || cfg.Password == "" {
			return nil, errors.New("enter the username and password of dockarr's user on the NAS")
		}
		return &synology{c: c, username: cfg.Username, password: cfg.Password}, nil
	}
	return nil, fmt.Errorf("unknown kind of NAS %q", cfg.Kind)
}

// BaseURL makes the address setting a URL: a host name or IP becomes
// https://host. Paths, queries and logins aren't allowed.
func BaseURL(addr string) (*url.URL, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil, errors.New("enter the NAS's address")
	}
	if !strings.Contains(addr, "://") {
		addr = "https://" + addr
	}
	u, err := url.Parse(addr)
	switch {
	case err != nil, u.Host == "", u.Hostname() == "":
		return nil, errors.New("the NAS's address should be a host name or IP, like 192.168.1.20 or https://nas.local")
	case u.Scheme != "https" && u.Scheme != "http":
		return nil, errors.New("the NAS's address must start with https:// or http://")
	case u.User != nil, u.RawQuery != "", u.Fragment != "", strings.Trim(u.Path, "/") != "":
		return nil, errors.New("enter only the NAS's address, without a path")
	}
	return &url.URL{Scheme: u.Scheme, Host: u.Host}, nil
}
