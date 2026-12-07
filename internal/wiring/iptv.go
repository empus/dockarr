package wiring

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// IPTV sources are added to Dispatcharr from dockarr: an M3U playlist, an
// Xtream Codes login, or an XMLTV guide. Like indexers, their logins go
// straight to Dispatcharr; dockarr never stores or returns them, nor a
// playlist's address, which often carries the login. Only its host is shown.

// Source kinds.
const (
	KindM3U    = "m3u"
	KindXtream = "xtream"
	KindGuide  = "epg"
)

// IPTVSource is a playlist or guide in Dispatcharr.
type IPTVSource struct {
	ID         int    `json:"id"`
	Kind       string `json:"kind" enum:"m3u,xtream,epg"`
	Name       string `json:"name"`
	Host       string `json:"host" doc:"Where it's fetched from, without the path or login"`
	Active     bool   `json:"active"`
	Status     string `json:"status" doc:"Dispatcharr's state for it, e.g. success, fetching, parsing or error"`
	Message    string `json:"message,omitempty" doc:"Dispatcharr's last message about it"`
	MaxStreams int    `json:"maxStreams,omitempty" doc:"Channels it can play at once; 0 is no limit"`
}

// NewIPTVSource is a source to add. Its login passes through to Dispatcharr.
type NewIPTVSource struct {
	Kind       string `json:"kind" enum:"m3u,xtream,epg"`
	Name       string `json:"name" minLength:"1" maxLength:"100"`
	URL        string `json:"url" minLength:"1" maxLength:"2000" doc:"The playlist's or guide's address; for Xtream Codes, the server's"`
	Username   string `json:"username,omitempty" maxLength:"200"`
	Password   string `json:"password,omitempty" maxLength:"200"`
	MaxStreams int    `json:"maxStreams,omitempty" minimum:"0" maximum:"100" doc:"Channels your plan can play at once; 0 is no limit"`
}

// dispatcharrSource is a playlist or guide as Dispatcharr lists it. Its
// address and login are read only to find the host.
type dispatcharrSource struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	ServerURL   string `json:"server_url"`
	URL         string `json:"url"`
	AccountType string `json:"account_type"`
	Active      bool   `json:"is_active"`
	Status      string `json:"status"`
	Message     string `json:"last_message"`
	MaxStreams  int    `json:"max_streams"`
	Locked      bool   `json:"locked"` // Dispatcharr's own, e.g. the one holding custom streams
	Password    string `json:"password"`
}

func (d dispatcharrSource) public(kind string) IPTVSource {
	addr := d.ServerURL
	if kind == KindGuide {
		addr = d.URL
	}
	host := ""
	if u, err := url.Parse(addr); err == nil {
		host = u.Host
	}
	return IPTVSource{ID: d.ID, Kind: kind, Name: d.Name, Host: host, Active: d.Active, Status: d.Status,
		Message: redact(d.Message, d.Password), MaxStreams: d.MaxStreams}
}

var (
	// credParam is a login in a URL's query, e.g. password=… in an Xtream
	// Codes request Dispatcharr quotes in an error.
	credParam = regexp.MustCompile(`(?i)\b(pass(word)?|pwd|token|key|auth|secret)=[^&\s'"]*`)
	// credUser is a login in a URL itself: scheme://user:password@host.
	credUser = regexp.MustCompile(`://[^/\s:@]+:[^/\s@]+@`)
)

// redact removes logins from a message Dispatcharr wrote: its own error
// messages quote the URLs it fetched, logins and all.
func redact(msg, password string) string {
	if password != "" {
		msg = strings.ReplaceAll(msg, password, "…")
		msg = strings.ReplaceAll(msg, url.QueryEscape(password), "…")
	}
	msg = credParam.ReplaceAllString(msg, "$1=…")
	return credUser.ReplaceAllString(msg, "://…@")
}

func iptvSources(ctx context.Context, a api) ([]IPTVSource, error) {
	var accounts, guides []dispatcharrSource
	if err := a.get(ctx, "/m3u/accounts/", &accounts); err != nil {
		return nil, err
	}
	if err := a.get(ctx, "/epg/sources/", &guides); err != nil {
		return nil, err
	}
	out := []IPTVSource{}
	for _, s := range accounts {
		if s.Locked {
			continue
		}
		kind := KindM3U
		if s.AccountType == "XC" {
			kind = KindXtream
		}
		out = append(out, s.public(kind))
	}
	for _, s := range guides {
		// Dispatcharr makes a "dummy" guide of its own; only real ones are listed.
		if s.URL != "" {
			out = append(out, s.public(KindGuide))
		}
	}
	return out, nil
}

// liveAPI signs in to Dispatcharr for the Live TV pages.
func (w *Wirer) liveAPI(ctx context.Context) (api, error) {
	r, err := w.start(ctx, nil)
	if err != nil {
		return api{}, err
	}
	if !r.enabled("dispatcharr") {
		return api{}, &Rejected{"turn on Dispatcharr first"}
	}
	if !r.running(ctx, "dispatcharr") {
		return api{}, &Rejected{"Dispatcharr isn't running: run Deploy and connect in Settings → Live TV"}
	}
	return r.dispatcharr(ctx, io.Discard)
}

// IPTVSources lists Dispatcharr's playlists and guides.
func (w *Wirer) IPTVSources(ctx context.Context) ([]IPTVSource, error) {
	a, err := w.liveAPI(ctx)
	if err != nil {
		return nil, err
	}
	return iptvSources(ctx, a)
}

// checkSource validates a new source.
func checkSource(in NewIPTVSource) error {
	u, err := url.Parse(strings.TrimSpace(in.URL))
	switch {
	case in.Kind != KindM3U && in.Kind != KindXtream && in.Kind != KindGuide:
		return &Rejected{"choose an M3U playlist, an Xtream Codes login or a guide"}
	case strings.TrimSpace(in.Name) == "" || utf8.RuneCountInString(in.Name) > 100:
		return &Rejected{"give it a name of up to 100 characters"}
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "":
		return &Rejected{"enter an address starting with http:// or https://"}
	case in.Kind == KindXtream && (in.Username == "" || in.Password == ""):
		return &Rejected{"an Xtream Codes login needs its username and password"}
	case in.MaxStreams < 0 || in.MaxStreams > 100:
		return &Rejected{"streams at once must be from 0 (no limit) to 100"}
	}
	return nil
}

// AddIPTVSource adds a playlist or guide to Dispatcharr, which fetches it
// straight away. Its channels show in Plex once they're chosen in
// Dispatcharr and the guide is reloaded.
func (w *Wirer) AddIPTVSource(ctx context.Context, in NewIPTVSource) (IPTVSource, error) {
	if err := checkSource(in); err != nil {
		return IPTVSource{}, err
	}
	a, err := w.liveAPI(ctx)
	if err != nil {
		return IPTVSource{}, err
	}
	body := map[string]any{"name": strings.TrimSpace(in.Name), "is_active": true}
	if in.Username != "" || in.Password != "" {
		body["username"], body["password"] = in.Username, in.Password
	}
	path := "/m3u/accounts/"
	switch in.Kind {
	case KindGuide:
		path = "/epg/sources/"
		body["source_type"], body["url"] = "xmltv", strings.TrimSpace(in.URL)
	case KindXtream:
		body["account_type"], body["server_url"], body["max_streams"] = "XC", strings.TrimSpace(in.URL), in.MaxStreams
	default:
		body["account_type"], body["server_url"], body["max_streams"] = "STD", strings.TrimSpace(in.URL), in.MaxStreams
	}
	var made dispatcharrSource
	if err := a.exchange(ctx, http.MethodPost, path, body, &made); err != nil {
		return IPTVSource{}, rejectBad(err, in.Password)
	}
	return made.public(in.Kind), nil
}

// RemoveIPTVSource removes a playlist (with the channels Dispatcharr made
// from it) or a guide from Dispatcharr.
func (w *Wirer) RemoveIPTVSource(ctx context.Context, kind string, id int) error {
	path := map[string]string{KindM3U: "/m3u/accounts/", KindXtream: "/m3u/accounts/", KindGuide: "/epg/sources/"}[kind]
	if path == "" {
		return &Rejected{"unknown kind of source " + kind}
	}
	a, err := w.liveAPI(ctx)
	if err != nil {
		return err
	}
	if err := a.do(ctx, http.MethodDelete, fmt.Sprintf("%s%d/", path, id), nil, "", nil); err != nil {
		if isStatus(err, http.StatusNotFound) {
			return &Rejected{"Dispatcharr has no such source"}
		}
		return err
	}
	return nil
}

// rejectBad turns Dispatcharr refusing a source into a message to show,
// without its login.
func rejectBad(err error, password string) error {
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusBadRequest {
		return &Rejected{"Dispatcharr: " + redact(se.body, password)}
	}
	return errors.New(redact(err.Error(), password))
}
