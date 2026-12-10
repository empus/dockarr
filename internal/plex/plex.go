// Package plex is the part of Plex's APIs dockarr uses: signing in to a Plex
// account with a PIN (plex.tv), finding the account's servers, claiming a new
// server, and a server's libraries.
package plex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Plex's public endpoints.
const (
	TV      = "https://plex.tv"
	Clients = "https://clients.plex.tv"
	Product = "dockarr"
)

// ErrBadToken means Plex refused the token: sign in again.
var ErrBadToken = errors.New("Plex refused the token; sign in again")

// ErrNotFound means Plex has no such item.
var ErrNotFound = errors.New("Plex has no such item")

// Account calls plex.tv as one dockarr install (ClientID, a stable UUID).
type Account struct {
	HTTP     *http.Client
	TV       string // TV, or a test server
	Clients  string // Clients, or a test server
	ClientID string
}

// PIN is a sign-in in progress: the user approves Code at AuthURL.
type PIN struct {
	ID        int       `json:"id"`
	Code      string    `json:"code"`
	AuthToken string    `json:"authToken"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// User is the signed-in Plex account.
type User struct {
	Username string `json:"username"`
	Email    string `json:"email"`
}

// Server is a Plex Media Server the account owns.
type Server struct {
	Name        string       `json:"name"`
	ID          string       `json:"clientIdentifier"`
	Owned       bool         `json:"owned"`
	Provides    string       `json:"provides"`
	Presence    bool         `json:"presence"`
	Connections []Connection `json:"connections"`
}

// Connection is one way to reach a server.
type Connection struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	URI      string `json:"uri"`
	Local    bool   `json:"local"`
	Relay    bool   `json:"relay"`
	IPv6     bool   `json:"IPv6"`
}

// LAN returns the server's local IPv4 connection, which the stack's apps
// use over plain HTTP.
func (s Server) LAN() (Connection, bool) {
	for _, c := range s.Connections {
		if c.Local && !c.Relay && !c.IPv6 {
			return c, true
		}
	}
	return Connection{}, false
}

func do(ctx context.Context, hc *http.Client, method, u string, header http.Header, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return err
	}
	req.Header = header
	req.Header.Set("Accept", "application/json")
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return ErrBadToken
	case res.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case res.StatusCode/100 != 2:
		return fmt.Errorf("Plex answered HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	case out == nil || len(raw) == 0:
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (a *Account) header(token string) http.Header {
	h := http.Header{"X-Plex-Product": {Product}, "X-Plex-Client-Identifier": {a.ClientID}}
	if token != "" {
		h.Set("X-Plex-Token", token)
	}
	return h
}

// NewPIN starts a sign-in.
func (a *Account) NewPIN(ctx context.Context) (PIN, error) {
	var p PIN
	err := do(ctx, a.HTTP, http.MethodPost, a.TV+"/api/v2/pins?strong=true", a.header(""), &p)
	return p, err
}

// CheckPIN returns the PIN, with its AuthToken once the user approved it.
func (a *Account) CheckPIN(ctx context.Context, id int) (PIN, error) {
	var p PIN
	err := do(ctx, a.HTTP, http.MethodGet, fmt.Sprintf("%s/api/v2/pins/%d", a.TV, id), a.header(""), &p)
	return p, err
}

// AuthURL is where the user approves a PIN.
func (a *Account) AuthURL(p PIN) string {
	q := url.Values{"clientID": {a.ClientID}, "code": {p.Code}, "context[device][product]": {Product}}
	return "https://app.plex.tv/auth#?" + q.Encode()
}

// User returns the account a token belongs to, or ErrBadToken.
func (a *Account) User(ctx context.Context, token string) (User, error) {
	var u User
	err := do(ctx, a.HTTP, http.MethodGet, a.TV+"/api/v2/user", a.header(token), &u)
	return u, err
}

// Servers lists the servers the account owns.
func (a *Account) Servers(ctx context.Context, token string) ([]Server, error) {
	var all []Server
	if err := do(ctx, a.HTTP, http.MethodGet, a.Clients+"/api/v2/resources?includeHttps=1&includeRelay=1", a.header(token), &all); err != nil {
		return nil, err
	}
	var out []Server
	for _, s := range all {
		if s.Owned && strings.Contains(s.Provides, "server") {
			out = append(out, s)
		}
	}
	return out, nil
}

// ClaimToken returns a token that signs a new server in to the account on
// its first start. It expires within minutes.
func (a *Account) ClaimToken(ctx context.Context, token string) (string, error) {
	var out struct{ Token string }
	err := do(ctx, a.HTTP, http.MethodGet, a.TV+"/api/claim/token.json", a.header(token), &out)
	return out.Token, err
}

// PMS calls one Plex Media Server.
type PMS struct {
	HTTP  *http.Client
	URL   string // e.g. http://192.168.1.5:32400
	Token string
}

// Identity is what a server says about itself without a token.
type Identity struct {
	MachineIdentifier string `json:"machineIdentifier"`
	Claimed           bool   `json:"claimed"`
	Version           string `json:"version"`
}

// Section is a library.
type Section struct {
	Key       string     `json:"key"`
	Type      string     `json:"type"` // "show" or "movie"
	Title     string     `json:"title"`
	Locations []Location `json:"Location"`
}

// Location is a folder of a library, as Plex sees it.
type Location struct {
	Path string `json:"path"`
}

func (p *PMS) call(ctx context.Context, method, path string, q url.Values, out any) error {
	u := p.URL + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return do(ctx, p.HTTP, method, u, http.Header{"X-Plex-Token": {p.Token}}, out)
}

// Identity reports the server's ID and whether it's claimed. A server that's
// starting answers 503 for a minute or so.
func (p *PMS) Identity(ctx context.Context) (Identity, error) {
	var out struct{ MediaContainer Identity }
	err := p.call(ctx, http.MethodGet, "/identity", nil, &out)
	return out.MediaContainer, err
}

// Sections lists the libraries.
func (p *PMS) Sections(ctx context.Context) ([]Section, error) {
	var out struct {
		MediaContainer struct{ Directory []Section }
	}
	err := p.call(ctx, http.MethodGet, "/library/sections", nil, &out)
	return out.MediaContainer.Directory, err
}

// AddSection creates a TV ("show") or Movies ("movie") library of one folder.
func (p *PMS) AddSection(ctx context.Context, name, kind, folder string) error {
	agent, scanner := "tv.plex.agents.series", "Plex TV Series"
	if kind == "movie" {
		agent, scanner = "tv.plex.agents.movie", "Plex Movie"
	}
	q := url.Values{"name": {name}, "type": {kind}, "agent": {agent}, "scanner": {scanner}, "language": {"en-US"}, "location": {folder}}
	return p.call(ctx, http.MethodPost, "/library/sections", q, nil)
}

// ScanFolder has Plex scan one folder of a library for new or changed
// files, as Sonarr and Radarr do after an import.
func (p *PMS) ScanFolder(ctx context.Context, section, folder string) error {
	return p.call(ctx, http.MethodGet, "/library/sections/"+url.PathEscape(section)+"/refresh", url.Values{"path": {folder}}, nil)
}

// SetPrefs changes server settings, e.g. customConnections.
func (p *PMS) SetPrefs(ctx context.Context, prefs url.Values) error {
	return p.call(ctx, http.MethodPut, "/:/prefs", prefs, nil)
}
