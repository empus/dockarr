package setup

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/plex"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/tautulli"
)

// The Plex step signs in to the user's Plex account, then uses a Plex server
// they already have or runs a new one in the stack. Sonarr, Radarr, Seerr and
// Tautulli connect to whichever it is.

const (
	plexClientKey = "plex.client_id" // this install's Plex client identifier
	plexStackKey  = "plex.stack_id"  // the machine ID of the Plex server in the stack
	inStack       = "stack"          // the Plex choice that runs Plex in the stack
)

// stored reads one of dockarr's own settings from the store.
func (s *Service) stored(ctx context.Context, key string) (string, error) {
	rows, err := s.store.Settings(ctx)
	for _, r := range rows {
		if r.Key == key {
			return r.Value, nil
		}
	}
	return "", err
}

// saveStored saves one of dockarr's own settings.
func (s *Service) saveStored(ctx context.Context, key, value string) error {
	return s.store.SaveSettings(ctx, []store.Setting{{Key: key, Value: value}}, nil)
}

// PlexServer is a server the account owns, as the Plex step lists them.
type PlexServer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address" doc:"Its address on your network, empty if Plex doesn't know one"`
	Port    int    `json:"port"`
	Online  bool   `json:"online"`
	// Here: its address is this machine's.
	Here bool `json:"here" doc:"It runs on this machine"`
}

// PlexHere is a Plex container on this machine that isn't the stack's.
type PlexHere struct {
	Name    string `json:"name"`
	Project string `json:"project,omitempty" doc:"Its compose project, if any"`
	State   string `json:"state"`
	// Clash: it has the stack's Plex container name, so the stack's can't start.
	Clash bool `json:"clash" doc:"It has the name the stack's Plex would use"`
}

// PlexState is the Plex step's account and server choice.
type PlexState struct {
	SignedIn bool         `json:"signedIn"`
	User     string       `json:"user,omitempty"`
	Servers  []PlexServer `json:"servers"`
	Choice   string       `json:"choice" doc:"The server in use: a server ID, \"stack\", or empty"`
	StackOn  bool         `json:"stackOn" doc:"Plex Media Server is turned on in the stack"`
	Here     *PlexHere    `json:"here,omitempty" doc:"A Plex container on this machine that isn't the stack's"`
	Error    string       `json:"error,omitempty"`
}

func (s *Service) plexAccount(ctx context.Context) (*plex.Account, error) {
	id, err := s.stored(ctx, plexClientKey)
	if err != nil {
		return nil, err
	}
	if id == "" {
		b := make([]byte, 16)
		rand.Read(b)
		id = "dockarr-" + hex.EncodeToString(b)
		if err := s.saveStored(ctx, plexClientKey, id); err != nil {
			return nil, err
		}
	}
	return &plex.Account{HTTP: s.http, TV: s.PlexTV, Clients: s.PlexClients, ClientID: id}, nil
}

// PlexPIN starts a Plex sign-in. The user approves it at url; the "signin"
// action then waits for that.
func (s *Service) PlexPIN(ctx context.Context) (id int, authURL string, err error) {
	a, err := s.plexAccount(ctx)
	if err != nil {
		return 0, "", err
	}
	p, err := a.NewPIN(ctx)
	if err != nil {
		return 0, "", fmt.Errorf("start a Plex sign-in: %w", err)
	}
	return p.ID, a.AuthURL(p), nil
}

// Plex returns the signed-in account, its servers and the one in use.
func (s *Service) Plex(ctx context.Context) (PlexState, error) {
	st := PlexState{Servers: []PlexServer{}}
	e, err := s.env(ctx)
	if err != nil {
		return st, err
	}
	st.StackOn = plexInStack(e)
	if st.StackOn && e.global("plex_host") != "" {
		st.Choice = inStack
	}
	st.Here = s.plexHere(ctx, e)
	token := e.global("plex_token")
	if token == "" {
		return st, nil
	}
	a, err := s.plexAccount(ctx)
	if err != nil {
		return st, err
	}
	u, err := a.User(ctx, token)
	if err != nil {
		st.Error = err.Error()
		return st, nil
	}
	st.SignedIn, st.User = true, u.Username
	servers, err := a.Servers(ctx, token)
	if err != nil {
		st.Error = "list your Plex servers: " + err.Error()
	}
	// The server in the stack is listed as the stack choice, not as one of
	// the account's own.
	stackID, _ := s.stored(ctx, plexStackKey)
	for _, sv := range servers {
		if sv.ID == stackID && st.StackOn {
			continue
		}
		c, _ := sv.LAN()
		here := c.Address != "" && c.Address == e.global("lan_ip")
		st.Servers = append(st.Servers, PlexServer{ID: sv.ID, Name: sv.Name, Address: c.Address, Port: c.Port, Online: sv.Presence, Here: here})
		if st.Choice == "" && c.Address != "" && c.Address == e.global("plex_host") {
			st.Choice = sv.ID
		}
	}
	return st, nil
}

// plexHere finds a Plex container on this machine that isn't the stack's:
// one with the stack's Plex container name, else one running a Plex image.
func (s *Service) plexHere(ctx context.Context, e *env) *PlexHere {
	others, err := s.otherContainers(ctx, nil)
	if err != nil {
		return nil
	}
	mf, _ := s.stack.Catalog().Get("plex")
	name := stack.ContainerNameOf(mf, e.cfg)
	i := slices.IndexFunc(others, func(o otherContainer) bool { return o.Name == name })
	if i < 0 {
		i = slices.IndexFunc(others, func(o otherContainer) bool {
			img := strings.ToLower(o.Image)
			return strings.Contains(img, "pms-docker") || strings.Contains(img, "/plex:") || strings.HasSuffix(img, "/plex")
		})
	}
	if i < 0 {
		return nil
	}
	o := others[i]
	return &PlexHere{Name: o.Name, Project: o.Project, State: o.State, Clash: o.Name == name}
}

// plexSignIn waits for the user to approve the PIN, then keeps the token.
func (s *Service) plexSignIn(ctx context.Context, w io.Writer, _ *env, in Input) error {
	if in.Pin <= 0 {
		return &InputError{"start the sign-in with Sign in with Plex"}
	}
	a, err := s.plexAccount(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintln(w, "Waiting for you to sign in to Plex in the window that opened…")
	var token string
	var pinErr error
	s.waitFor(ctx, 10*time.Minute, func() bool {
		p, err := a.CheckPIN(ctx, in.Pin)
		switch {
		case err != nil:
			pinErr = err
			return true
		case !p.ExpiresAt.IsZero() && time.Now().After(p.ExpiresAt):
			pinErr = errors.New("the sign-in expired; try again")
			return true
		}
		token = p.AuthToken
		return token != ""
	})
	switch {
	case pinErr != nil:
		return pinErr
	case token == "":
		return errors.New("you didn't finish signing in to Plex; try again")
	}
	u, err := a.User(ctx, token)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Signed in to Plex as %s\n", u.Username)
	return s.stack.UpdateGlobal(ctx, map[string]string{"plex_token": token})
}

// choosePlex uses one of the account's servers, or a new one in the stack.
func (s *Service) choosePlex(ctx context.Context, w io.Writer, e *env, in Input) error {
	on := in.Plex == inStack
	if on {
		ip := e.global("lan_ip")
		if ip == "" {
			var err error
			if ip, err = s.detectLAN(ctx); err != nil {
				return err
			}
		}
		fmt.Fprintf(w, "Plex will run in the stack, at %s:32400\n", ip)
		if err := s.stack.UpdateGlobal(ctx, map[string]string{"lan_ip": ip, "plex_host": ip, "plex_port": "32400"}); err != nil {
			return err
		}
		return s.stack.UpdateService(ctx, "plex", &on, nil)
	}
	st, err := s.Plex(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(st.Servers, func(p PlexServer) bool { return p.ID == in.Plex })
	switch {
	case i < 0:
		return &InputError{"pick one of your Plex servers"}
	case st.Servers[i].Address == "":
		return &InputError{st.Servers[i].Name + " has no address on your network that Plex knows of; open it in Plex once so it reports one"}
	}
	p := st.Servers[i]
	fmt.Fprintf(w, "Using %s at %s:%d\n", p.Name, p.Address, p.Port)
	if err := s.stack.UpdateGlobal(ctx, map[string]string{"plex_host": p.Address, "plex_port": strconv.Itoa(p.Port)}); err != nil {
		return err
	}
	return s.stack.UpdateService(ctx, "plex", &on, nil)
}

func (s *Service) pms(e *env) *plex.PMS {
	return &plex.PMS{HTTP: s.http, URL: "http://" + net.JoinHostPort(e.global("plex_host"), e.global("plex_port")), Token: e.global("plex_token")}
}

func plexInStack(e *env) bool { sc := e.cfg.Services["plex"]; return sc != nil && sc.Enabled }

// setupPlex uses the server picked in the input (if any), starts a Plex
// server in the stack (signed in to the account, with TV and Movies
// libraries) when that's the choice, then connects Tautulli, Sonarr and Radarr.
func (s *Service) setupPlex(ctx context.Context, w io.Writer, e *env, in Input) error {
	if in.Plex != "" {
		if e.global("plex_token") == "" {
			return &InputError{"sign in to Plex first"}
		}
		if err := s.choosePlex(ctx, w, e, in); err != nil {
			return err
		}
		var err error
		if e, err = s.env(ctx); err != nil {
			return err
		}
	}
	switch {
	case e.global("plex_token") == "":
		return &InputError{"sign in to Plex first"}
	case e.global("plex_host") == "":
		return &InputError{"pick your Plex server first"}
	}
	if plexInStack(e) {
		if err := s.startPlex(ctx, w, e); err != nil {
			return err
		}
	}
	if err := s.deploy(ctx, w, e, "tautulli"); err != nil {
		return err
	}
	return s.wire(ctx, w, e)
}

// startPlex deploys Plex, claiming it for the account on its first start,
// and creates its libraries.
func (s *Service) startPlex(ctx context.Context, w io.Writer, e *env) error {
	pms := s.pms(e)
	if id, err := pms.Identity(ctx); err != nil || !id.Claimed {
		a, err := s.plexAccount(ctx)
		if err != nil {
			return err
		}
		claim, err := a.ClaimToken(ctx, e.global("plex_token"))
		if err != nil {
			return fmt.Errorf("get a claim token: %w", err)
		}
		if err := s.stack.UpdateService(ctx, "plex", nil, map[string]string{"claim_token": claim}); err != nil {
			return err
		}
	}
	if err := s.deploy(ctx, w, e, "plex"); err != nil {
		return err
	}
	fmt.Fprintln(w, "Waiting for Plex to start…")
	var id plex.Identity
	var err error
	s.waitFor(ctx, 3*time.Minute, func() bool { id, err = pms.Identity(ctx); return err == nil })
	switch {
	case err != nil:
		return fmt.Errorf("Plex didn't answer at %s: %w", pms.URL, err)
	case !id.Claimed:
		return errors.New("Plex didn't sign in to your account (its claim token lasts only minutes); run Set up Plex again")
	}
	fmt.Fprintf(w, "Plex %s is signed in to your account\n", id.Version)
	if err := s.saveStored(ctx, plexStackKey, id.MachineIdentifier); err != nil {
		return err
	}
	// Tell Plex its address on the LAN, so apps and players connect directly.
	if err := pms.SetPrefs(ctx, url.Values{"customConnections": {pms.URL}}); err != nil {
		fmt.Fprintf(w, "Couldn't set Plex's LAN address: %v\n", err)
	}
	sections, err := pms.Sections(ctx)
	if err != nil {
		return err
	}
	for _, lib := range []struct{ name, kind, dir string }{{"TV Shows", "show", "tv_dir"}, {"Movies", "movie", "movies_dir"}} {
		if slices.ContainsFunc(sections, func(sec plex.Section) bool { return sec.Type == lib.kind }) {
			continue
		}
		folder := "/data/" + s.folders(e)(ctx, e.global(lib.dir))
		fmt.Fprintf(w, "Adding the %s library: %s\n", lib.name, folder)
		if err := pms.AddSection(ctx, lib.name, lib.kind, folder); err != nil {
			return fmt.Errorf("add the %s library: %w", lib.name, err)
		}
	}
	return nil
}

// thisMachine reports whether host names the machine dockarr runs on.
func thisMachine(e *env, host string) bool {
	switch host {
	case "localhost", "127.0.0.1", "::1", "host.docker.internal", e.global("lan_ip"):
		return true
	}
	return false
}

func (s *Service) checkPlex(ctx context.Context, _ io.Writer, e *env) []Check {
	acct := Check{ID: "account", Label: "Plex account", Status: Fail, Detail: "sign in with Plex", Fix: "signin"}
	st, err := s.Plex(ctx)
	switch {
	case err != nil:
		acct.Detail = err.Error()
	case st.SignedIn:
		acct.Status, acct.Detail, acct.Fix = OK, "signed in as "+st.User, ""
	case st.Error != "":
		acct.Detail = st.Error
	}
	out := []Check{acct}
	if !st.SignedIn {
		return out
	}
	srv := Check{ID: "server", Label: "Plex server", Status: Fail, Fix: "connect"}
	pms := s.pms(e)
	if e.global("plex_host") == "" {
		srv.Detail, srv.Fix = "pick a server below, then Set up Plex", ""
		return append(out, srv)
	}
	id, err := pms.Identity(ctx)
	switch {
	case err != nil && plexInStack(e):
		srv.Detail = "not running yet. Set up Plex starts it."
	case err != nil:
		srv.Detail, srv.Fix = fmt.Sprintf("doesn't answer at %s: %v", pms.URL, err), ""
	case !id.Claimed:
		srv.Detail = "running, but not signed in to your account. Set up Plex signs it in."
	default:
		where := "your server"
		if plexInStack(e) {
			where = "in the stack"
		}
		srv.Status, srv.Fix, srv.Detail = OK, "", fmt.Sprintf("Plex %s, %s, at %s", id.Version, where, pms.URL)
	}
	out = append(out, srv)
	if srv.Status != OK {
		return out
	}
	lib := Check{ID: "libraries", Label: "Libraries", Status: OK}
	sections, err := pms.Sections(ctx)
	if err != nil {
		lib.Status, lib.Detail = Fail, err.Error()
		return append(out, lib)
	}
	var have, missing []string
	for _, k := range []struct{ kind, name, app string }{{"show", "TV", "sonarr"}, {"movie", "Movies", "radarr"}} {
		if sc := e.cfg.Services[k.app]; sc == nil || !sc.Enabled {
			continue
		}
		found := false
		for _, sec := range sections {
			if sec.Type == k.kind {
				found = true
				for _, l := range sec.Locations {
					have = append(have, sec.Title+" ("+l.Path+")")
				}
			}
		}
		if !found {
			missing = append(missing, k.name)
		}
	}
	lib.Detail = cmp.Or(strings.Join(have, ", "), "none yet")
	if len(missing) > 0 {
		lib.Status = Fail
		lib.Detail += "\nNo " + strings.Join(missing, " or ") + " library: Set up Plex adds it in the stack's Plex; add it yourself in your own Plex."
		if plexInStack(e) {
			lib.Fix = "connect"
		}
	}
	if h := e.global("plex_host"); e.local() && !plexInStack(e) && !thisMachine(e, h) {
		if lib.Status == OK {
			lib.Status = Warn
		}
		lib.Detail += "\nYour media is on this machine, so Plex on " + h + " can only play it if this machine shares the data folder with it " +
			"(over SMB or NFS) and its libraries point there. dockarr doesn't set that up."
	}
	out = append(out, lib)
	if sc := e.cfg.Services["tautulli"]; sc != nil && sc.Enabled {
		t := Check{ID: "tautulli", Label: "Tautulli", Status: OK, Detail: "watching " + pms.URL}
		if state, _, _ := s.containerState(ctx, "tautulli"); state != "running" {
			t.Status, t.Detail, t.Fix = Fail, "not running. Set up Plex starts it.", "connect"
		} else if err := s.tautulliAPI(ctx); err != nil {
			t.Status, t.Fix = Fail, "connect"
			t.Detail = "dockarr can't read its statistics (" + err.Error() + "). Set up Plex gives it dockarr's API key."
		} else {
			t.Detail += "; the Statistics page reads it"
		}
		out = append(out, t)
	}
	return out
}

// tautulliAPI checks that Tautulli's API answers to the key dockarr gave
// it, which the Statistics page uses.
func (s *Service) tautulliAPI(ctx context.Context) error {
	c := tautulli.New(func(ctx context.Context) (string, string, error) { return s.wirer.Endpoint(ctx, "tautulli") })
	var info json.RawMessage
	return c.Call(ctx, "get_tautulli_info", nil, 0, &info)
}
