package wiring

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// Dispatcharr turns IPTV playlists and guides, and MediaMTX's streams, into
// channels Plex tunes like an HDHomeRun. dockarr creates its admin with the
// app login (Dispatcharr's own first-run setup), limits it to the local
// network, and adds a channel for each MediaMTX stream. IPTV sources are
// added from Settings → Live TV (iptv.go).

// localNetworks are the addresses Dispatcharr lets in: this machine, the
// private ranges (your network and Docker's) and IPv6 local addresses.
const localNetworks = "127.0.0.0/8,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,::1/128,fc00::/7,fe80::/10"

// networkKeys are Dispatcharr's network access lists: its web UI and API,
// streams, the Xtream Codes API it serves, and its M3U and guide output.
var networkKeys = []string{"UI", "STREAMS", "XC_API", "M3U_EPG"}

// dispatcharr signs in to Dispatcharr with the app login, creating its admin
// with it first when it has none (a new install). Dispatcharr only allows
// that from the local network, which dockarr is on.
func (r *run) dispatcharr(ctx context.Context, out io.Writer) (api, error) {
	base, err := r.locate("dispatcharr")
	if err != nil {
		return api{}, err
	}
	a := api{http: r.HTTP, base: base + "/api"}
	var setup struct {
		Exists bool `json:"superuser_exists"`
	}
	if err := r.ready(ctx, out, "Dispatcharr", func() error { return a.get(ctx, "/accounts/initialize-superuser/", &setup) }); err != nil {
		return api{}, err
	}
	user, pass := r.cfg.Global["app_username"], r.cfg.Global["app_password"]
	// Dispatcharr throttles sign-ins, so a token is reused while it works.
	sum := sha256.Sum256([]byte(base + "\n" + user + "\n" + pass))
	login := hex.EncodeToString(sum[:])
	if tok := r.dispatcharrToken.get(login); tok != "" {
		a.header, a.key = "Authorization", "Bearer "+tok
		if err := a.get(ctx, "/accounts/users/me/", nil); err == nil {
			return a, nil
		}
		a.header, a.key = "", ""
	}
	if !setup.Exists {
		fmt.Fprintf(out, "  creating its admin, %s, with the app login\n", user)
		if err := a.send(ctx, http.MethodPost, "/accounts/initialize-superuser/", map[string]string{"username": user, "password": pass}); err != nil {
			return api{}, fmt.Errorf("create its admin: %w", err)
		}
	}
	var tok struct{ Access string }
	err = a.exchange(ctx, http.MethodPost, "/accounts/token/", map[string]string{"username": user, "password": pass}, &tok)
	if unauthorized(err) || isStatus(err, http.StatusBadRequest) {
		return api{}, fmt.Errorf("Dispatcharr refused the app login (%s). Its admin was made with another password: sign in to Dispatcharr and change it to the app password", user)
	}
	if err != nil {
		return api{}, fmt.Errorf("sign in: %w", err)
	}
	r.dispatcharrToken.set(login, tok.Access)
	a.header, a.key = "Authorization", "Bearer "+tok.Access
	return a, nil
}

// tokenCache keeps one app's access token, for the login it was made with.
type tokenCache struct {
	mu           sync.Mutex
	login, token string
}

func (c *tokenCache) get(login string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.login != login {
		return ""
	}
	return c.token
}

func (c *tokenCache) set(login, token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.login, c.token = login, token
}

func (r *run) wireDispatcharr(ctx context.Context, out io.Writer) error {
	a, err := r.dispatcharr(ctx, out)
	if err != nil {
		return err
	}
	return errors.Join(dispatcharrNetwork(ctx, out, a), r.wireStreams(ctx, out, a))
}

// coreSetting is one of Dispatcharr's settings.
type coreSetting struct {
	ID    int            `json:"id"`
	Key   string         `json:"key"`
	Value map[string]any `json:"value"`
}

// openLists returns Dispatcharr's network access lists that let in any
// address: empty ones (Dispatcharr then allows everyone, except for its M3U
// and guide output) and ones with 0.0.0.0/0 or ::/0. Lists the user
// narrowed themselves are left alone.
func openLists(value map[string]any) []string {
	var open []string
	for _, k := range networkKeys {
		v, _ := value[k].(string)
		if v == "" && k != "M3U_EPG" || strings.Contains(v, "0.0.0.0/0") || strings.Contains(v, "::/0") {
			open = append(open, k)
		}
	}
	return open
}

// dispatcharrNetwork limits Dispatcharr to the local network.
func dispatcharrNetwork(ctx context.Context, out io.Writer, a api) error {
	s, err := networkSetting(ctx, a)
	if err != nil {
		return err
	}
	open := openLists(s.Value)
	if len(open) == 0 {
		return nil
	}
	if s.Value == nil {
		s.Value = map[string]any{}
	}
	for _, k := range open {
		s.Value[k] = localNetworks
	}
	fmt.Fprintf(out, "  limiting %s to your network\n", strings.Join(open, ", "))
	return a.send(ctx, http.MethodPatch, fmt.Sprintf("/core/settings/%d/", s.ID), map[string]any{"value": s.Value})
}

func networkSetting(ctx context.Context, a api) (coreSetting, error) {
	var all []coreSetting
	if err := a.get(ctx, "/core/settings/", &all); err != nil {
		return coreSetting{}, err
	}
	i := slices.IndexFunc(all, func(s coreSetting) bool { return s.Key == "network_access" })
	if i < 0 {
		return coreSetting{}, errors.New("this version of Dispatcharr has no network access setting")
	}
	return all[i], nil
}

// page is a page of a Dispatcharr list.
type page[T any] struct {
	Results []T `json:"results"`
}

// dispatcharrChannels counts the channels it offers Plex.
func dispatcharrChannels(ctx context.Context, a api) (int, error) {
	var p struct {
		Count int `json:"count"`
	}
	err := a.get(ctx, "/channels/channels/?page_size=1", &p)
	return p.Count, err
}

// checkDispatcharr reports whether dockarr can sign in, its network limits,
// its IPTV sources and channels.
func (r *run) checkDispatcharr(ctx context.Context, c *checker) {
	a, err := r.dispatcharr(ctx, io.Discard)
	if err != nil {
		c.fail("%v", err)
		return
	}
	c.good("signed in with the app login")
	if s, err := networkSetting(ctx, a); err != nil {
		c.fail("read its network access: %v", err)
	} else if open := openLists(s.Value); len(open) > 0 {
		c.caution("%s open to any address; Deploy and connect limits them to your network", strings.Join(open, ", "))
	} else {
		c.good("your network only")
	}
	sources, err := iptvSources(ctx, a)
	if err != nil {
		c.fail("list its sources: %v", err)
		return
	}
	for _, s := range sources {
		if s.Status == "error" {
			c.caution("%s: %s", s.Name, firstLine(s.Message))
		}
	}
	n, err := dispatcharrChannels(ctx, a)
	switch {
	case err != nil:
		c.fail("list its channels: %v", err)
	case n == 0 && len(sources) == 0:
		c.caution("no channels yet: add an IPTV playlist below, then choose its channels in Dispatcharr")
	case n == 0:
		c.caution("no channels yet: open Dispatcharr to choose which of your playlists' channels to show")
	default:
		c.good(plural(len(sources), "source") + ", " + plural(n, "channel"))
	}
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}
