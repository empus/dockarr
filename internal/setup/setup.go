// Package setup is the first-run wizard: a fixed list of steps, each with
// checks against the real host and stack, and actions that fix what the
// checks find (mount the NAS, deploy the VPN, configure qBittorrent).
package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/cloudflare"
	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/plex"
	"github.com/empus/dockarr/internal/registry"
	"github.com/empus/dockarr/internal/safehttp"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/store"
	"github.com/empus/dockarr/internal/wiring"
)

// Check outcomes.
const (
	OK   = "ok"
	Warn = "warn"
	Fail = "fail"
	Skip = "skip"
)

// Check is the result of one test.
type Check struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status" enum:"ok,warn,fail,skip"`
	Detail string `json:"detail,omitempty"`
	Fix    string `json:"fix,omitempty" doc:"Action of this step that can fix it"`
	// Problems: each thing that's wrong, and the repair that puts just it right.
	Problems []wiring.Problem `json:"problems,omitempty" doc:"Each thing that's wrong, e.g. \"qBittorrent category tv-sonarr → tv\""`
}

// Step is one wizard step with its latest check results.
type Step struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Done      bool       `json:"done"`
	Skipped   bool       `json:"skipped" doc:"None of the services it sets up is turned on"`
	Checks    []Check    `json:"checks"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"`
}

// Input carries the values some actions need.
type Input struct {
	Protocol string   `json:"protocol,omitempty" enum:"nfs,smb" doc:"How to mount the NAS share (mount); empty means nfs. SMB uses the saved smb_username and smb_password"`
	Server   string   `json:"server,omitempty" doc:"NAS host name or IP (mount)"`
	Export   string   `json:"export,omitempty" doc:"NFS export path on the NAS (mount, nfs)"`
	Options  string   `json:"options,omitempty" doc:"NFS mount options (mount, nfs); empty uses the defaults"`
	Share    string   `json:"share,omitempty" doc:"SMB share name on the NAS (mount, smb)"`
	Pin      int      `json:"pin,omitempty" doc:"Plex sign-in PIN to wait for (signin)"`
	Plex     string   `json:"plex,omitempty" doc:"Plex server to use: a server ID from GET /api/setup/plex, or \"stack\" (plex connect)"`
	Replace  []string `json:"replace,omitempty" maxItems:"64" doc:"Names whose records dockarr didn't create, to replace with dockarr's (domain connect, tunnel or sync)"`
	App      string   `json:"app,omitempty" pattern:"^[a-z][a-z0-9_]*$" maxLength:"64" doc:"The app to repair (apps repair)"`
	Repairs  []string `json:"repairs,omitempty" maxItems:"8" doc:"The repairs to make in it, from its check's problems (apps repair)"`
}

// ErrBusy means another setup task is running.
var ErrBusy = errors.New("another setup task is running")

// Running is the setup task in progress.
type Running struct {
	Step   string    `json:"step"`
	Action string    `json:"action" doc:"\"check\" or one of the step's actions"`
	Since  time.Time `json:"since"`
	TaskID string    `json:"taskId,omitempty" doc:"Follow its output at /api/stream/tasks/{taskId}"`
}

// InputError is a bad request: unknown step or action, or invalid input.
type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

// env is what a check or action needs, loaded once per task.
type env struct {
	cfg  *stack.Config
	user string // "puid:pgid"
}

func (e *env) global(k string) string { return e.cfg.Global[k] }

func (e *env) service(id, k string) string { return e.cfg.Services[id].Values[k] }

// on reports whether a service is turned on.
func (e *env) on(id string) bool { sc := e.cfg.Services[id]; return sc != nil && sc.Enabled }

func (e *env) globalInt(k string) int {
	n, _ := strconv.Atoi(e.cfg.Global[k])
	return n
}

type action func(ctx context.Context, w io.Writer, e *env, in Input) error

type stepDef struct {
	id, title string
	check     func(ctx context.Context, w io.Writer, e *env) []Check
	actions   map[string]action
	needs     []string // skipped unless one of these services is on; none means always
}

// Service runs the wizard.
type Service struct {
	store   store.Store
	stack   *stack.Manager
	docker  host.Docker
	machine host.Machine // where the stack's folders, mounts and ports are
	wirer   *wiring.Wirer
	http    *http.Client
	// notifier sends alerts; its URLs are replaceable in tests.
	notifier notify.Client
	// Alerts, when set, also gets every alert (the IRC bots).
	Alerts func(notify.Message)
	// registry lists images' tags, for updates.
	registry registry.Client
	upd      updateState
	// Self is this dockarr, for updating itself (self_update.go).
	Self Self
	// TraceURL reports the caller's public IP and the time (Cloudflare's
	// /cdn-cgi/trace format). These URLs are replaceable in tests.
	TraceURL      string
	CloudflareAPI string
	PlexTV        string
	PlexClients   string
	// Wait is how long to wait between polls; shortened in tests.
	Wait time.Duration

	steps      []stepDef
	busy       sync.Mutex
	running    *Running // guarded by mu
	mu         sync.Mutex
	results    map[string]Step
	killSwitch Check  // last kill switch test
	shareOwner string // what the NAS stores new files as, when not the stack user (nas_owner.go)

	// held are the apps a backup or restore stopped, which self-heal leaves
	// alone (backup.go).
	held map[string]bool
	// appsStarted are when WatchApps last started an app that hadn't.
	appsStarted map[string]time.Time
	// vpnTold is set while healVPN has reported a problem that isn't over.
	vpnTold bool
	// notifyFails counts alerts in a row that couldn't be delivered.
	notifyFails int
	// Self-heal state (heal.go, vpn_pin.go). healMu serialises heal rounds and
	// server switches; the fields below it are guarded by mu.
	healMu        sync.Mutex
	serverList    serverList
	failedServers map[string]time.Time // servers moved away from
	vpnBadSince   time.Time            // when the VPN stopped working, zero while it works
	lastMove      time.Time            // last automatic server move
	vpnSeen       VPNStatus            // the VPN at the last heal round
	announced     map[string]time.Time // torrent hash → last re-announce by dockarr
	appsDown      map[string]int       // app → heal rounds in a row it has been unhealthy or restarting
	disks         diskState            // the share and scratch disk at the last heal round
	nas           nasState             // the NAS monitor (nas_monitor.go)
}

// New wires the wizard.
func New(st store.Store, stk *stack.Manager, d host.Docker, m host.Machine, wr *wiring.Wirer) *Service {
	s := &Service{
		store: st, stack: stk, docker: d, machine: m, wirer: wr,
		http:          safehttp.Client(15 * time.Second),
		TraceURL:      "https://www.cloudflare.com/cdn-cgi/trace",
		CloudflareAPI: cloudflare.API,
		PlexTV:        plex.TV,
		PlexClients:   plex.Clients,
		Wait:          2 * time.Second,
		results:       map[string]Step{},
	}
	s.notifier = notify.Client{HTTP: s.http, DiscordAPI: notify.DiscordAPI, PushoverAPI: notify.PushoverAPI}
	s.registry = registry.Client{HTTP: safehttp.Client(30 * time.Second)}
	s.steps = []stepDef{
		{"services", "Services", s.checkServices, nil, nil},
		{"host", "Host", s.checkHost, map[string]action{"freeports": s.freePorts, "rename": s.renameContainers}, nil},
		{"scratch", "Scratch disk", s.checkScratch, map[string]action{"prepare": s.prepareScratch}, nil},
		{"nas", "Media share", s.checkMediaShare, map[string]action{"mount": s.mountNAS, "prepare": s.prepareNAS, "startup": s.startupNAS, "owner": s.matchOwner}, nil},
		{"vpn", "VPN", s.checkVPN, map[string]action{"deploy": s.deployVPN, "killswitch": s.testKillSwitch, "switch": s.switchServer}, []string{gluetun}},
		{"downloads", "qBittorrent", s.checkDownloads, map[string]action{"deploy": s.deployQbit, "syncport": s.syncPort}, []string{"qbittorrent"}},
		{"usenet", "Usenet", s.checkUsenet, map[string]action{"deploy": s.deployUsenet}, []string{"sabnzbd"}},
		{"apps", "Apps", s.checkApps, map[string]action{"deploy": s.deployApps, "repair": s.repairApp, "moveshows": s.moveLibrary("sonarr"), "movemovies": s.moveLibrary("radarr")}, nil},
		{"indexers", "Indexers", s.checkIndexers, map[string]action{"sync": s.syncIndexers}, []string{"prowlarr"}},
		{"plex", "Plex", s.checkPlex, map[string]action{"signin": s.plexSignIn, "connect": s.setupPlex}, []string{"plex", "tautulli", "seerr"}},
		{"livetv", "Live TV", s.checkLiveTV, map[string]action{"deploy": s.setupLiveTV, "register": s.registerLiveTV}, wiring.LiveTV},
		{"domain", "Domain", s.checkDomain, map[string]action{"connect": s.setupNames, "tunnel": s.setupPublic, "sync": s.syncDNS}, []string{"traefik", stack.TunnelService}},
		{"requests", "Requests", s.checkRequests, map[string]action{"connect": s.setupRequests}, []string{"seerr"}},
		{"notify", "Notifications", s.checkNotify, map[string]action{"test": s.testNotify, "seerr": s.seerrNotify}, nil},
		{"backups", "Backups", s.checkBackups, map[string]action{"run": s.backUpNow}, nil},
	}
	return s
}

func doneKey(id string) string { return "setup.done." + id }

// Steps returns every step with its saved progress and latest checks, and
// whether all of them are done (or skipped).
func (s *Service) Steps(ctx context.Context) ([]Step, bool, error) {
	rows, err := s.store.Settings(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("load setup progress: %w", err)
	}
	cfg, err := s.stack.Config(ctx)
	if err != nil {
		return nil, false, err
	}
	done := map[string]bool{}
	for _, r := range rows {
		done[r.Key] = r.Value == "true"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Step, len(s.steps))
	complete := true
	for i, d := range s.steps {
		st := s.results[d.id]
		st.ID, st.Title, st.Done = d.id, d.title, done[doneKey(d.id)]
		st.Skipped = len(d.needs) > 0 && !slices.ContainsFunc(d.needs, func(id string) bool {
			sc := cfg.Services[id]
			return sc != nil && sc.Enabled
		})
		if st.Checks == nil {
			st.Checks = []Check{}
		}
		complete = complete && (st.Done || st.Skipped)
		out[i] = st
	}
	return out, complete, nil
}

// SetDone marks a step done (only when its latest checks have no failures)
// or not done.
func (s *Service) SetDone(ctx context.Context, id string, done bool) error {
	if s.def(id) == nil {
		return &InputError{"unknown step " + id}
	}
	if !done {
		return s.store.SaveSettings(ctx, nil, []string{doneKey(id)})
	}
	s.mu.Lock()
	st, checked := s.results[id]
	s.mu.Unlock()
	if !checked {
		return &InputError{"run the checks first"}
	}
	for _, c := range st.Checks {
		if c.Status == Fail {
			return &InputError{c.Label + ": " + c.Detail}
		}
	}
	return s.store.SaveSettings(ctx, []store.Setting{{Key: doneKey(id), Value: "true"}}, nil)
}

func (s *Service) def(id string) *stepDef {
	for i := range s.steps {
		if s.steps[i].id == id {
			return &s.steps[i]
		}
	}
	return nil
}

// Prepare validates and reserves a step's action ("check" runs only the
// checks). The returned function performs it and then re-runs the step's
// checks; call it once, usually in a background task.
func (s *Service) Prepare(step, name string, in Input) (func(context.Context, io.Writer) error, error) {
	d := s.def(step)
	if d == nil {
		return nil, &InputError{"unknown step " + step}
	}
	act, ok := d.actions[name]
	if !ok && name != "check" {
		return nil, &InputError{fmt.Sprintf("step %s has no action %s", step, name)}
	}
	if name == "mount" {
		if err := validateMount(&in); err != nil {
			return nil, err
		}
	}
	release, err := s.reserve(step, name)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, w io.Writer) error {
		defer release()
		e, err := s.env(ctx)
		if err != nil {
			return err
		}
		var actErr error
		if act != nil {
			if actErr = act(ctx, w, e, in); actErr != nil {
				fmt.Fprintf(w, "Failed: %v\n", actErr)
			}
			if fresh, err := s.env(ctx); err == nil {
				e = fresh // the action may have changed settings
			}
		}
		fmt.Fprintln(w, "Running checks…")
		checks := d.check(ctx, w, e)
		now := time.Now()
		s.mu.Lock()
		s.results[step] = Step{Checks: checks, CheckedAt: &now}
		s.mu.Unlock()
		s.checkEvents(ctx, d, checks)
		for _, c := range checks {
			fmt.Fprintf(w, "[%s] %s %s\n", c.Status, c.Label, c.Detail)
		}
		return actErr
	}, nil
}

// reserve marks a setup task as running, or fails with ErrBusy while
// another one is. Call release when it's done.
func (s *Service) reserve(step, action string) (release func(), err error) {
	if !s.busy.TryLock() {
		if r := s.Running(); r != nil {
			return nil, fmt.Errorf("%w (%s: %s, for %s); wait for it to finish", ErrBusy, r.Step, r.Action, time.Since(r.Since).Round(time.Second))
		}
		return nil, ErrBusy
	}
	s.mu.Lock()
	s.running = &Running{Step: step, Action: action, Since: time.Now()}
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.running = nil
		s.mu.Unlock()
		s.busy.Unlock()
	}, nil
}

// Running returns the setup task in progress, or nil.
func (s *Service) Running() *Running {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running == nil {
		return nil
	}
	r := *s.running
	return &r
}

// SetTaskID records the task running the current setup action.
func (s *Service) SetTaskID(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running != nil {
		s.running.TaskID = id
	}
}

// OS is where the stack's folders and mounts live: "linux" or "darwin".
func (s *Service) OS() string { return s.machine.OS() }

// mac reports whether dockarr runs natively on macOS next to Docker Desktop.
func (s *Service) mac() bool { return s.OS() == "darwin" }

func (s *Service) env(ctx context.Context) (*env, error) {
	cfg, err := s.stack.Config(ctx)
	if err != nil {
		return nil, err
	}
	return &env{cfg: cfg, user: cfg.Global["puid"] + ":" + cfg.Global["pgid"]}, nil
}

// waitFor polls fn until it reports true, the context ends, or timeout passes.
func (s *Service) waitFor(ctx context.Context, timeout time.Duration, fn func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if fn() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(s.Wait):
		}
	}
}
