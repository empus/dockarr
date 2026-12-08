package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/nas"
)

const (
	nasDownAfter = 5 * time.Minute
	nasSubject   = "NAS"
)

// nasKinds name each kind of NAS for people.
var nasKinds = map[string]string{nas.UniFi: "UniFi UNAS", nas.TrueNAS: "TrueNAS", nas.Unraid: "Unraid", nas.Synology: "Synology"}

// nasKeyHelp says where each kind of NAS makes API keys.
var nasKeyHelp = map[string]string{
	nas.UniFi:   "UniFi OS → Settings → Control Plane → Integrations",
	nas.TrueNAS: "TrueNAS: your user menu → API Keys, as a user with the Read-Only Administrator role",
	nas.Unraid:  "Unraid: Settings → Management Access → API Keys, with the Viewer role",
}

// NASStatus is the NAS as last read, for the Storage page and the Overview.
type NASStatus struct {
	Kind    string       `json:"kind" doc:"The nas_type setting"`
	Name    string       `json:"name" doc:"The kind of NAS, for people"`
	Reading *nas.Reading `json:"reading,omitempty" doc:"The last good reading"`
	Error   string       `json:"error,omitempty" doc:"Why the last reading failed"`
	ReadAt  *time.Time   `json:"readAt,omitempty" doc:"When the last good reading was taken"`
}

// nasState is the NAS monitor's state between heal rounds, guarded by mu.
type nasState struct {
	cfg       nas.Config
	provider  nas.Provider
	snap      *nas.Reading
	err       string
	tried     time.Time // the last reading, good or not
	readAt    time.Time // the last good reading
	failSince time.Time // zero while readings work
	down      bool      // told it can't be read
	refused   bool      // the NAS refused the credentials: not retried until they change
	told      map[string]string
	alerts    []string // the NAS's own alerts passed on, still active
}

// nasConfig is how to reach the NAS, when monitoring is set up.
func nasConfig(e *env) (nas.Config, bool) {
	cfg := nas.Config{
		Kind: e.global("nas_type"), URL: e.global("nas_url"), APIKey: e.global("nas_api_key"), Username: e.global("nas_username"),
		Password: e.global("nas_password"), SkipTLSVerify: e.global("nas_skip_tls_verify") == "true",
	}
	return cfg, cfg.Ready()
}

func nasLimits(e *env) nas.Limits {
	return nas.Limits{
		WarnPct: e.globalInt("share_warn_pct"), FullPct: e.globalInt("share_full_pct"),
		DiskTemp: e.globalInt("nas_disk_temp_max"), Forward: e.global("nas_forward_alerts"),
	}
}

// WatchNAS reads the NAS every minute (a Synology every 15) when monitoring
// is set up, and tells you about each problem once, when it's over, and when
// the NAS can't be read for 5 minutes. Refused credentials aren't tried
// again until they change.
func (s *Service) WatchNAS(ctx context.Context, note Note) {
	e, err := s.env(ctx)
	if err != nil {
		return
	}
	cfg, ok := nasConfig(e)
	s.mu.Lock()
	st := &s.nas
	if !ok || cfg != st.cfg {
		*st = nasState{cfg: cfg}
	}
	if !ok || st.refused || time.Since(st.tried) < nas.Every(cfg.Kind) {
		s.mu.Unlock()
		return
	}
	st.tried = time.Now()
	p := st.provider
	s.mu.Unlock()

	if p == nil {
		if p, err = nas.New(cfg); err == nil {
			s.mu.Lock()
			s.nas.provider = p
			s.mu.Unlock()
		}
	}
	var snap nas.Reading
	if err == nil {
		snap, err = p.Read(ctx)
	}
	for _, n := range s.nasRead(cfg, snap, err, nasLimits(e)) {
		note(n.Subject, n.Message, n.ok)
	}
}

type nasNote struct {
	nas.Problem
	ok bool
}

// nasRead records a reading and returns what to tell.
func (s *Service) nasRead(cfg nas.Config, snap nas.Reading, err error, l nas.Limits) []nasNote {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := &s.nas
	if st.cfg != cfg {
		return nil // the settings changed while it read
	}
	now := time.Now()
	if err != nil {
		st.err = nasErr(cfg.Kind, err)
		switch {
		case errors.Is(err, nas.ErrAuth):
			st.refused, st.down = true, true
			return []nasNote{{nas.Problem{Subject: nasSubject, Message: st.err}, false}}
		case st.failSince.IsZero():
			st.failSince = now
		case !st.down && now.Sub(st.failSince) >= nasDownAfter:
			st.down = true
			msg := fmt.Sprintf("Can't be read for %d minutes: %s", int(now.Sub(st.failSince).Minutes()), st.err)
			return []nasNote{{nas.Problem{Subject: nasSubject, Message: msg}, false}}
		}
		return nil
	}
	var out []nasNote
	if st.down {
		out = append(out, nasNote{nas.Problem{Subject: nasSubject, Message: "Read again."}, true})
	}
	st.snap, st.err, st.readAt, st.failSince, st.down = &snap, "", now, time.Time{}, false
	if st.told == nil {
		st.told = map[string]string{}
	}
	seen := map[string]bool{}
	var alerts []string
	for _, p := range nas.Problems(snap, l) {
		if p.Subject == nas.AlertsSubject {
			alerts = append(alerts, p.Message)
			if !slices.Contains(st.alerts, p.Message) {
				out = append(out, nasNote{p, false})
			}
			continue
		}
		seen[p.Subject] = true
		if st.told[p.Subject] != p.Message {
			st.told[p.Subject] = p.Message
			out = append(out, nasNote{p, false})
		}
	}
	for subject := range st.told {
		if !seen[subject] {
			delete(st.told, subject)
			out = append(out, nasNote{nas.Problem{Subject: subject, Message: "OK again."}, true})
		}
	}
	if len(st.alerts) > 0 && len(alerts) == 0 {
		out = append(out, nasNote{nas.Problem{Subject: nas.AlertsSubject, Message: "The NAS has no alerts any more."}, true})
	}
	st.alerts = alerts
	return out
}

// nasErr explains a failed reading.
func nasErr(kind string, err error) string {
	switch {
	case errors.Is(err, nas.ErrAuth) && kind == nas.Synology:
		return "The NAS refused dockarr's username or password. Check them in Settings → Media share."
	case errors.Is(err, nas.ErrAuth):
		return "The NAS refused dockarr's API key. Create a new one (" + nasKeyHelp[kind] + ") and enter it in Settings → Media share."
	case errors.Is(err, nas.ErrUnavailable):
		return "The NAS answered with its web page instead of its API: it's probably starting or updating."
	}
	m := err.Error()
	return strings.ToUpper(m[:1]) + m[1:] + "."
}

// NAS returns the NAS as last read, or nil when monitoring isn't set up.
func (s *Service) NAS() *NASStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.nas
	if !st.cfg.Ready() {
		return nil
	}
	out := &NASStatus{Kind: st.cfg.Kind, Name: nasKinds[st.cfg.Kind], Reading: st.snap, Error: st.err}
	if !st.readAt.IsZero() {
		out.ReadAt = &st.readAt
	}
	return out
}

// checkNASAPI reads the NAS once with the saved settings, for the Media
// share step.
func (s *Service) checkNASAPI(ctx context.Context, w io.Writer, e *env) []Check {
	api := Check{ID: "nasapi", Label: "NAS monitoring"}
	health := Check{ID: "nashealth", Label: "NAS health", Status: Skip}
	kind := e.global("nas_type")
	cfg, ok := nasConfig(e)
	switch {
	case nasKinds[kind] == "":
		api.Status, api.Detail = Skip, "off"
		return []Check{api}
	case !ok && e.local():
		api.Status, api.Detail = Skip, "off (enter a NAS address to monitor one)"
		return []Check{api}
	case !ok:
		api.Status, api.Detail = Skip, "to see the NAS's pools, disks and health, enter its address and API key above"
		if kind == nas.Synology {
			api.Detail = "to see the NAS's pools, disks and health, enter its address and dockarr's username and password on it above"
		}
		if src, _, _, err := s.shareMount(ctx, w, e.global("data_dir")); err == nil && strings.Contains(src, ":") {
			api.Detail += " (the share comes from " + strings.SplitN(src, ":", 2)[0] + ")"
		}
		return []Check{api}
	}
	p, err := nas.New(cfg)
	var snap nas.Reading
	if err == nil {
		snap, err = p.Read(ctx)
	}
	if err != nil {
		api.Status, api.Detail = Fail, nasErr(kind, err)
		if errors.Is(err, nas.ErrUnavailable) {
			api.Status = Warn
		}
		return []Check{api, health}
	}
	sys := snap.System
	api.Status = OK
	api.Detail = fmt.Sprintf("%s %q, %s: %d pool%s, %d disk%s", sys.Model, sys.Name, sys.Version,
		len(snap.Pools), plural(len(snap.Pools)), len(snap.Disks), plural(len(snap.Disks)))
	if problems := nas.Problems(snap, nasLimits(e)); len(problems) > 0 {
		var why []string
		for _, p := range problems {
			why = append(why, p.Subject+": "+p.Message)
		}
		health.Status, health.Detail = Warn, strings.Join(why, " · ")
	} else {
		health.Status, health.Detail = OK, "every pool and disk is healthy"
		if t := hottest(snap.Disks); t != nil {
			health.Detail += fmt.Sprintf("; the hottest disk is at %d °C", *t)
		}
	}
	return []Check{api, health}
}

func hottest(disks []nas.Disk) *int {
	var t *int
	for _, d := range disks {
		if d.Temp != nil && (t == nil || *d.Temp > *t) {
			t = d.Temp
		}
	}
	return t
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// checkMediaShare is the Media share step: the share, then the NAS's API.
func (s *Service) checkMediaShare(ctx context.Context, w io.Writer, e *env) []Check {
	return append(s.checkNAS(ctx, w, e), s.checkNASAPI(ctx, w, e)...)
}
