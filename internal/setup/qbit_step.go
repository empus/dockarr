package setup

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const qbitTempPath = "/scratch/incomplete"

// qbitSavePath is where finished torrents go: the share's existing torrents
// folder, whatever its case.
func (s *Service) qbitSavePath(ctx context.Context, e *env) string {
	return "/data/" + s.shareDir(ctx, e, e.global("torrents_dir"))
}

// qbitCategoryPaths maps each download category to its folder on the share,
// using existing folders whatever their case.
func (s *Service) qbitCategoryPaths(ctx context.Context, e *env) map[string]string {
	paths := map[string]string{}
	for i, dir := range categoryDirs(e) {
		paths[categories(e)[i]] = "/data/" + s.shareDir(ctx, e, dir)
	}
	return paths
}

// setCategories creates or updates qBittorrent's categories so each one saves
// into its folder. Other categories are left alone.
func (s *Service) setCategories(ctx context.Context, w io.Writer, e *env) error {
	have, _ := s.qbitCategories(ctx)
	for name, path := range s.qbitCategoryPaths(ctx, e) {
		call := "torrents/createCategory"
		if _, ok := have[name]; ok {
			call = "torrents/editCategory"
		}
		fmt.Fprintf(w, "Category %s saves to %s\n", name, path)
		form := url.Values{"category": {name}, "savePath": {path}}.Encode()
		if _, err := s.qbitAPI(ctx, call, "--post-data="+form); err != nil {
			return fmt.Errorf("set qBittorrent category %s: %w", name, err)
		}
	}
	return nil
}

type qbitCategory struct {
	SavePath string `json:"savePath"`
}

func (s *Service) qbitCategories(ctx context.Context) (map[string]qbitCategory, error) {
	raw, err := s.qbitAPI(ctx, "torrents/categories")
	if err != nil {
		return nil, err
	}
	var cats map[string]qbitCategory
	return cats, json.Unmarshal(raw, &cats)
}

func (s *Service) qbitConf() string {
	return filepath.Join(s.stack.Paths().AppData, qbit, "qBittorrent", "qBittorrent.conf")
}

func (s *Service) qbitAPI(ctx context.Context, path string, wgetArgs ...string) ([]byte, error) {
	return s.inGluetun(ctx, "http://127.0.0.1:8080/api/v2/"+path, wgetArgs...)
}

func (s *Service) qbitReady(ctx context.Context) bool {
	v, err := s.qbitAPI(ctx, "app/version")
	return err == nil && len(v) > 0
}

// deployQbit deploys qBittorrent, lets it write its own config once, then
// stops it, sets dockarr's values in the config file and starts it again.
func (s *Service) deployQbit(ctx context.Context, w io.Writer, e *env, _ Input) error {
	if !s.vpnUp(ctx) {
		return errors.New("connect the VPN first (previous step)")
	}
	if e.global("app_password") == "" {
		return &InputError{"set the app login password first"}
	}
	if err := s.applyOrStart(ctx, w, qbit); err != nil {
		return err
	}
	fmt.Fprintln(w, "Waiting for qBittorrent to write its config…")
	if !s.waitFor(ctx, 90*time.Second, func() bool { _, err := os.Stat(s.qbitConf()); return err == nil }) {
		return fmt.Errorf("qBittorrent didn't create %s; check its logs", s.qbitConf())
	}
	s.waitFor(ctx, 30*time.Second, func() bool { return s.qbitReady(ctx) })
	fmt.Fprintln(w, "Stopping qBittorrent to configure it")
	if _, err := s.docker.Run(ctx, w, "stop", qbit); err != nil {
		return err
	}
	if err := s.writeQbitConf(e, s.qbitSavePath(ctx, e)); err != nil {
		return err
	}
	fmt.Fprintln(w, "Starting qBittorrent")
	// Recreated so it joins gluetun's current network, even if gluetun was
	// replaced since qBittorrent was created.
	if err := s.stack.Recreate(ctx, w, qbit); err != nil {
		return err
	}
	if !s.waitFor(ctx, 60*time.Second, func() bool { return s.qbitReady(ctx) }) {
		return errors.New("qBittorrent's API didn't answer on localhost within a minute")
	}
	if err := s.setCategories(ctx, w, e); err != nil {
		return err
	}
	return s.syncPort(ctx, w, e, Input{})
}

func (s *Service) writeQbitConf(e *env, savePath string) error {
	path := s.qbitConf()
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read qBittorrent config: %w", err)
	}
	conf := string(raw)
	set := func(section, key, value string) { conf = setINI(conf, section, key, value) }
	set("BitTorrent", `Session\DefaultSavePath`, savePath)
	set("BitTorrent", `Session\TempPath`, qbitTempPath)
	set("BitTorrent", `Session\TempPathEnabled`, "true")
	// Automatic torrent management, so a torrent added with a category (as
	// Sonarr and Radarr do) is saved in that category's folder.
	set("BitTorrent", `Session\DisableAutoTMMByDefault`, "false")
	set("BitTorrent", `Session\QueueingSystemEnabled`, "true")
	set("BitTorrent", `Session\MaxActiveDownloads`, e.service(qbit, "max_active_downloads"))
	set("WebUI", "LocalHostAuth", "false") // gluetun's port-forward command and dockarr call the API from localhost
	// Otherwise logins fail when the host port differs from 8080 (it's a stack
	// setting). CSRF protection stays on.
	set("WebUI", "HostHeaderValidation", "false")
	set("WebUI", "Username", e.global("app_username"))
	set("WebUI", "Password_PBKDF2", qbitPassword(e.global("app_password")))
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	// In place, so the file keeps its owner (the container user).
	if err := os.WriteFile(path, []byte(conf), info.Mode().Perm()); err != nil {
		return fmt.Errorf("write qBittorrent config: %w", err)
	}
	return nil
}

// qbitPassword hashes a Web UI password the way qBittorrent stores it:
// PBKDF2-HMAC-SHA512, 100000 iterations, 16-byte salt, 64-byte key.
func qbitPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, _ := pbkdf2.Key(sha512.New, password, salt, 100000, 64)
	return `"@ByteArray(` + base64.StdEncoding.EncodeToString(salt) + ":" + base64.StdEncoding.EncodeToString(key) + `)"`
}

// qbitLoginMatches reports whether qBittorrent's config holds the app login,
// checking the password against its stored PBKDF2 hash.
func (s *Service) qbitLoginMatches(e *env) bool {
	raw, err := os.ReadFile(s.qbitConf())
	if err != nil || e.global("app_password") == "" {
		return false
	}
	var user, hash, section string
	for _, l := range strings.Split(string(raw), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			section = l
		} else if k, v, _ := strings.Cut(l, "="); section == "[WebUI]" && k == "Username" {
			user = v
		} else if section == "[WebUI]" && k == "Password_PBKDF2" {
			hash = v
		}
	}
	saltB64, keyB64, ok := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(hash, `"@ByteArray(`), `)"`), ":")
	salt, err1 := base64.StdEncoding.DecodeString(saltB64)
	want, err2 := base64.StdEncoding.DecodeString(keyB64)
	if user != e.global("app_username") || !ok || err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha512.New, e.global("app_password"), salt, 100000, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// setINI sets key=value in [section] of a QSettings-style INI file, adding
// the key or section if missing.
func setINI(conf, section, key, value string) string {
	lines := strings.Split(strings.TrimRight(conf, "\n"), "\n")
	header := "[" + section + "]"
	start := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == header {
			start = i
			break
		}
	}
	if start < 0 {
		if len(lines) > 0 && lines[0] != "" {
			lines = append(lines, "")
		}
		lines = append(lines, header, key+"="+value)
		return strings.Join(lines, "\n") + "\n"
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
			end = i
			break
		}
		if strings.HasPrefix(lines[i], key+"=") {
			lines[i] = key + "=" + value
			return strings.Join(lines, "\n") + "\n"
		}
	}
	insert := end
	for insert > start+1 && strings.TrimSpace(lines[insert-1]) == "" {
		insert--
	}
	lines = append(lines[:insert], append([]string{key + "=" + value}, lines[insert:]...)...)
	return strings.Join(lines, "\n") + "\n"
}

// vpnInterface is gluetun's tunnel interface (its VPN_INTERFACE default).
const vpnInterface = "tun0"

// syncPort does what gluetun's port forwarding up command does: sets
// qBittorrent's listen port to the forwarded port, on the tunnel's interface.
func (s *Service) syncPort(ctx context.Context, w io.Writer, e *env, _ Input) error {
	port := s.forwardedPort(ctx)
	if port == 0 {
		return errors.New("gluetun has no forwarded port yet")
	}
	if e == nil {
		var err error
		if e, err = s.env(ctx); err != nil {
			return err
		}
	}
	max, _ := strconv.Atoi(e.service(qbit, "max_active_downloads"))
	fmt.Fprintf(w, "Setting qBittorrent's listen port to %d, on the VPN's interface %s, and %d active downloads\n", port, vpnInterface, max)
	prefs := fmt.Sprintf(`{"listen_port":%d,"current_network_interface":%q,"random_port":false,"upnp":false,"queueing_enabled":true,"max_active_downloads":%d}`,
		port, vpnInterface, max)
	if _, err := s.qbitAPI(ctx, "app/setPreferences", "--post-data=json="+prefs); err != nil {
		return err
	}
	s.note(ctx, w, qbitKey, qbitFingerprint(e))
	return nil
}

// TouchesQbit reports whether applying these services (none means all) can
// restart gluetun or qBittorrent, so qBittorrent must be synced afterwards.
func TouchesQbit(ids []string) bool {
	return len(ids) == 0 || slices.Contains(ids, gluetun) || slices.Contains(ids, qbit)
}

// SyncQbit points a running qBittorrent at the VPN once both are up.
// gluetun does this when its port forwarding starts, but misses it if
// qBittorrent isn't answering yet; and when gluetun's tunnel stops (gluetun
// restarting or being replaced), it binds qBittorrent to lo with no port.
// So dockarr runs it after anything it does that restarts either.
func (s *Service) SyncQbit(ctx context.Context, w io.Writer) error {
	if st, _, err := s.containerState(ctx, qbit); err != nil || st != "running" {
		return nil
	}
	fmt.Fprintln(w, "Waiting for the VPN's forwarded port and qBittorrent's API")
	if !s.waitFor(ctx, 2*time.Minute, func() bool { return s.forwardedPort(ctx) > 0 && s.qbitReady(ctx) }) {
		return errors.New("the VPN's forwarded port or qBittorrent didn't come up within 2 minutes; use Sync port in Setup → qBittorrent")
	}
	return s.syncPort(ctx, w, nil, Input{})
}

type qbitPrefs struct {
	SavePath        string `json:"save_path"`
	TempPath        string `json:"temp_path"`
	TempPathEnabled bool   `json:"temp_path_enabled"`
	Queueing        bool   `json:"queueing_enabled"`
	MaxDownloads    int    `json:"max_active_downloads"`
	ListenPort      int    `json:"listen_port"`
	Interface       string `json:"current_network_interface"`
	AutoTMM         bool   `json:"auto_tmm_enabled"`
}

func (s *Service) checkDownloads(ctx context.Context, w io.Writer, e *env) []Check {
	run := Check{ID: "running", Label: "qBittorrent running", Fix: "deploy"}
	vpn := Check{ID: "network", Label: "All its traffic goes through the VPN", Fix: "deploy"}
	api := Check{ID: "api", Label: "Configured by dockarr", Fix: "deploy"}
	paths := Check{ID: "paths", Label: "Download folders and queue", Fix: "deploy"}
	cats := Check{ID: "categories", Label: "Categories (" + strings.Join(categories(e), ", ") + ")", Fix: "deploy"}
	port := Check{ID: "port", Label: "Listens on the VPN's forwarded port", Fix: "syncport"}
	all := []*Check{&run, &vpn, &api, &paths, &cats, &port}
	skipRest := func(from int) []Check {
		out := make([]Check, len(all))
		for i, c := range all {
			if i >= from {
				c.Status, c.Fix = Skip, ""
			}
			out[i] = *c
		}
		return out
	}

	status, _, err := s.containerState(ctx, qbit)
	switch {
	case err != nil:
		run.Detail = "not deployed yet. Set the app login password, then Deploy."
	case status != "running":
		run.Detail = status
	}
	if err != nil || status != "running" {
		run.Status = Fail
		return skipRest(1)
	}
	run.Status, run.Detail, run.Fix = OK, "running", ""

	mode, _ := s.docker.Run(ctx, nil, "inspect", "-f", "{{.HostConfig.NetworkMode}}", qbit)
	gid, _ := s.docker.Run(ctx, nil, "inspect", "-f", "{{.Id}}", gluetun)
	if strings.TrimSpace(mode) == "container:"+strings.TrimSpace(gid) && gid != "" {
		vpn.Status, vpn.Detail, vpn.Fix = OK, "shares gluetun's network, so the kill switch covers it", ""
	} else {
		vpn.Status, vpn.Detail = Fail, "not attached to gluetun's network ("+strings.TrimSpace(mode)+"). Apply gluetun and qBittorrent again."
	}

	raw, err := s.qbitAPI(ctx, "app/preferences")
	var p qbitPrefs
	if err != nil || json.Unmarshal(raw, &p) != nil {
		api.Status, api.Detail = Fail, "its API doesn't accept requests from localhost yet. Deploy to configure it."
		return skipRest(3)
	}
	if s.qbitLoginMatches(e) {
		api.Status, api.Detail, api.Fix = OK, "Web UI login is the app login ("+e.global("app_username")+")", ""
	} else {
		api.Status, api.Detail = Fail, "its Web UI login isn't the app login. Set the app login above, then Deploy and configure."
	}

	want, _ := strconv.Atoi(e.service(qbit, "max_active_downloads"))
	if strings.TrimSuffix(p.SavePath, "/") == s.qbitSavePath(ctx, e) {
		if p.TempPathEnabled && strings.TrimSuffix(p.TempPath, "/") == qbitTempPath && p.Queueing && p.MaxDownloads == want && p.AutoTMM {
			paths.Status, paths.Fix = OK, ""
		}
	}
	paths.Detail = fmt.Sprintf("saves to %s, incomplete in %s, %d active downloads", p.SavePath, p.TempPath, p.MaxDownloads)
	if !p.AutoTMM {
		paths.Detail += "; categories aren't used to choose folders (automatic torrent management is off)"
	}
	if paths.Status != OK {
		paths.Status = Fail
	}

	have, err := s.qbitCategories(ctx)
	var wrong []string
	catPaths := s.qbitCategoryPaths(ctx, e)
	for _, name := range categories(e) {
		if got, ok := have[name]; !ok {
			wrong = append(wrong, name+" is missing")
		} else if strings.TrimSuffix(got.SavePath, "/") != catPaths[name] {
			wrong = append(wrong, name+" saves to "+got.SavePath+", not "+catPaths[name])
		}
	}
	switch {
	case err != nil:
		cats.Status, cats.Detail = Fail, "can't read categories: "+err.Error()
	case len(wrong) > 0:
		cats.Status, cats.Detail = Fail, strings.Join(wrong, "; ")
	default:
		var parts []string
		for _, name := range categories(e) {
			parts = append(parts, name+" → "+catPaths[name])
		}
		cats.Status, cats.Detail, cats.Fix = OK, strings.Join(parts, ", "), ""
	}

	switch fwd := s.forwardedPort(ctx); {
	case fwd == 0:
		port.Status, port.Detail, port.Fix = Warn, "gluetun has no forwarded port yet", ""
	case p.Interface != vpnInterface:
		port.Status, port.Detail = Fail, fmt.Sprintf("qBittorrent is bound to the %q interface, not the VPN's (%s), so it can't reach peers or trackers. gluetun does this while its tunnel is down.", p.Interface, vpnInterface)
	case p.ListenPort == fwd:
		port.Status, port.Detail, port.Fix = OK, fmt.Sprintf("port %d; gluetun updates it whenever the port changes", fwd), ""
	default:
		port.Status, port.Detail = Fail, fmt.Sprintf("qBittorrent listens on %d, but the forwarded port is %d", p.ListenPort, fwd)
	}
	return skipRest(len(all))
}
