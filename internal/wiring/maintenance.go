package wiring

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/empus/dockarr/internal/catalog"
)

// qbitManageConfig is qbit_manage's config.yml. Tagging is on, and share
// limits with a seeding preset and tracker overrides (see seedingLimits). Every command that
// deletes or moves files (orphan and unregistered clean-up, the recycle bin,
// share-limit clean-up, category moves) is off.
const qbitManageConfig = `commands:
  dry_run: false
  recheck: false
  cat_update: false
  tag_update: true
  rem_unregistered: false
  tag_tracker_error: true
  rem_orphaned: false
  tag_nohardlinks: true
  share_limits: %t
  skip_cleanup: true
  skip_qb_version_check: true
qbt:
  host: %s
  user: !ENV QBT_USER
  pass: !ENV QBT_PASS
settings:
  force_auto_tmm: false
  tracker_error_tag: issue
  nohardlinks_tag: noHL
%sdirectory:
  root_dir: %s/
cat:
%s
tracker:
%snohardlinks:
%s
recyclebin:
  enabled: false
%s`

// qbitManageFile renders qbit_manage's config.yml from the current settings:
// where it goes, its content (marked with a hash of the settings, so an
// unchanged config isn't rewritten), and a line saying what it sets.
func (r *run) qbitManageFile(ctx context.Context) (file, content, summary string, err error) {
	root := r.share(ctx, "torrents_dir")
	var cats, nohl []string
	for _, k := range []string{"tv_category", "movies_category"} {
		c := r.cfg.Global[k]
		cats = append(cats, fmt.Sprintf("  %s: /data/%s", strconv.Quote(c), r.folders(ctx, r.cfg.Global["torrents_dir"]+"/"+c)))
		nohl = append(nohl, fmt.Sprintf("  %s: {}", strconv.Quote(c)))
	}
	host := strings.TrimPrefix(r.url("qbittorrent"), "http://")
	values := r.cfg.Services["qbit_manage"].Values
	preset := values["seeding"]
	overrides, err := catalog.ParseTrackerLimits(values["tracker_limits"])
	if err != nil {
		return "", "", "", fmt.Errorf("tracker overrides: %w", err)
	}
	trackers, limits := seedingLimits(preset, []string{r.cfg.Global["tv_category"], r.cfg.Global["movies_category"]}, overrides)
	tag := ""
	if _, ok := seedPresets[preset]; ok {
		tag = "  private_tag: private\n"
	}
	body := fmt.Sprintf(qbitManageConfig, limits != "", host, tag, root, strings.Join(cats, "\n"), trackers, strings.Join(nohl, "\n"), limits)
	sum := sha256.Sum256([]byte(body))
	mark := "# Written by dockarr (settings " + hex.EncodeToString(sum[:6]) + "). qbit_manage may add its defaults; dockarr rewrites this file when its settings change.\n"
	file = filepath.Join(r.Stack.Paths().AppData, "qbit_manage", "config.yml")
	summary = fmt.Sprintf("%s; nothing is deleted or moved (root %s)", seedingSummary(preset, len(overrides)), root)
	return file, mark + body, summary, nil
}

// wireQbitManage writes qbit_manage's config with the share's real folders,
// and restarts it when the config changed. A copy of what it wrote is kept
// beside it (lastWritten), so the next change can be shown as a diff
// against it, not against qbit_manage's own additions.
func (r *run) wireQbitManage(ctx context.Context, out io.Writer) error {
	fmt.Fprintln(out, "  finding the torrent folders on the share")
	file, content, summary, err := r.qbitManageFile(ctx)
	if err != nil {
		return err
	}
	mark, _, _ := strings.Cut(content, "\n")
	if old, err := os.ReadFile(file); err == nil && bytes.Contains(old, []byte(mark)) {
		fmt.Fprintln(out, "  config.yml is up to date")
		return nil
	}
	fmt.Fprintf(out, "  writing config.yml: %s\n", summary)
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write qbit_manage's config: %w", err)
	}
	if err := os.WriteFile(lastWritten(file), []byte(content), 0o644); err != nil {
		return fmt.Errorf("keep a copy of qbit_manage's config: %w", err)
	}
	// dockarr created the file, so it may give it to the container's user,
	// who rewrites it with its defaults.
	uid, _ := strconv.Atoi(r.cfg.Global["puid"])
	gid, _ := strconv.Atoi(r.cfg.Global["pgid"])
	os.Chown(file, uid, gid)
	_, err = r.Docker.Run(ctx, out, "restart", r.Stack.Container("qbit_manage"))
	return err
}

// wireCleanuparr creates Cleanuparr's login (the app login) the first time,
// then connects it to Sonarr, Radarr and qBittorrent. Its cleaners keep
// their defaults (off), except dockarr's stall rule (see wireStalled).
func (r *run) wireCleanuparr(ctx context.Context, out io.Writer) error {
	base, err := r.locate("cleanuparr")
	if err != nil {
		return err
	}
	a := api{http: r.HTTP, base: base + "/api", header: "Authorization"}
	login := map[string]string{"username": r.cfg.Global["app_username"], "password": r.cfg.Global["app_password"]}
	err = r.ready(ctx, out, "Cleanuparr", func() error {
		err := a.send(ctx, http.MethodPost, "/auth/setup/account", login)
		if setUpBefore(err) {
			return nil // the login exists already
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("create the login: %w", err)
	}
	if err := a.do(ctx, http.MethodPost, "/auth/setup/complete", nil, "", nil); err != nil && !setUpBefore(err) {
		return fmt.Errorf("finish its setup: %w", err)
	}
	var tok struct {
		Tokens struct {
			AccessToken string `json:"accessToken"`
		} `json:"tokens"`
	}
	if err := a.post(ctx, "/auth/login", login, &tok); err != nil || tok.Tokens.AccessToken == "" {
		return fmt.Errorf("sign in with the app login (%s): %v", r.cfg.Global["app_username"], err)
	}
	a.key = "Bearer " + tok.Tokens.AccessToken
	for _, id := range []string{"sonarr", "radarr"} {
		if !r.enabled(id) {
			continue
		}
		var cfg struct {
			Instances []struct{ Name, URL string } `json:"instances"`
		}
		if err := a.get(ctx, "/configuration/"+id, &cfg); err != nil {
			return err
		}
		if len(cfg.Instances) > 0 {
			continue // connected before; keep what's there
		}
		mf, _ := r.Stack.Catalog().Get(id)
		version := map[string]int{"sonarr": 4, "radarr": 6}[id]
		fmt.Fprintf(out, "  connecting %s\n", mf.Name)
		inst := map[string]any{"enabled": true, "name": mf.Name, "url": r.url(id), "apiKey": r.cfg.Services[id].Values["api_key"], "version": version}
		if err := a.send(ctx, http.MethodPost, "/configuration/"+id+"/instances", inst); err != nil {
			return fmt.Errorf("connect %s: %w", mf.Name, err)
		}
	}
	if err := wireStalled(ctx, out, a, r.cfg.Services["cleanuparr"].Values["replace_stalled"] == "true"); err != nil {
		return err
	}
	if !r.enabled("qbittorrent") {
		return nil
	}
	var dc struct {
		Clients []map[string]any `json:"clients"`
	}
	if err := a.get(ctx, "/configuration/download_client", &dc); err != nil {
		return err
	}
	host := r.url("qbittorrent")
	for _, c := range dc.Clients {
		if name, _ := c["typeName"].(string); !strings.EqualFold(name, "qBittorrent") {
			continue
		}
		// Connected before: only follow qBittorrent into or out of the VPN.
		if have, _ := c["host"].(string); strings.TrimSuffix(have, "/") == host {
			return nil
		}
		fmt.Fprintf(out, "  pointing Cleanuparr's qBittorrent at %s\n", host)
		c["host"] = host // the password comes back masked, which Cleanuparr keeps
		return a.send(ctx, http.MethodPut, fmt.Sprintf("/configuration/download_client/%v", c["id"]), c)
	}
	fmt.Fprintln(out, "  connecting qBittorrent")
	return a.send(ctx, http.MethodPost, "/configuration/download_client", map[string]any{
		"enabled": true, "name": "qBittorrent", "typeName": "qBittorrent", "host": host,
		"username": r.cfg.Global["app_username"], "password": r.cfg.Global["app_password"],
	})
}

// post sends v as JSON and decodes the answer into out.
func (a api) post(ctx context.Context, path string, v, out any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return a.do(ctx, http.MethodPost, path, bytes.NewReader(b), "application/json", out)
}

// setUpBefore reports whether Cleanuparr refused a setup call because it
// was done before: 409 while its setup is still open, 403 ("Setup already
// completed") once it's finished.
func setUpBefore(err error) bool {
	return isStatus(err, http.StatusConflict) || isStatus(err, http.StatusForbidden)
}

func isStatus(err error, code int) bool {
	se, ok := err.(*statusError)
	return ok && se.code == code
}
