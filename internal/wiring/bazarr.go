package wiring

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// bazarrClient reads Bazarr's API key from its config file (it can't be set
// from outside) and returns a client for its API.
func (r *run) bazarrClient() (api, error) {
	base, err := r.locate("bazarr")
	if err != nil {
		return api{}, err
	}
	raw, err := os.ReadFile(filepath.Join(r.Stack.Paths().AppData, "bazarr", "config", "config.yaml"))
	if err != nil {
		return api{}, fmt.Errorf("read Bazarr's API key: %w", err)
	}
	var conf struct {
		Auth struct{ APIKey string } `yaml:"auth"`
	}
	if err := yaml.Unmarshal(raw, &conf); err != nil || conf.Auth.APIKey == "" {
		return api{}, errors.Join(errors.New("no API key in Bazarr's config file yet"), err)
	}
	return api{r.HTTP, base + "/api", "X-API-KEY", conf.Auth.APIKey}, nil
}

type bazarrSettings struct {
	General map[string]any `json:"general"`
	Auth    struct {
		Type, Username, Password string
	} `json:"auth"`
	Sonarr, Radarr struct {
		IP     string `json:"ip"`
		Port   int    `json:"port"`
		APIKey string `json:"apikey"`
	}
}

// wireBazarr connects Bazarr to Sonarr and Radarr and sets its login.
func (r *run) wireBazarr(ctx context.Context, out io.Writer) error {
	var a api
	err := r.ready(ctx, out, "Bazarr", func() (err error) {
		if a, err = r.bazarrClient(); err != nil {
			return err
		}
		return a.get(ctx, "/system/status", nil)
	})
	if err != nil {
		return err
	}
	form := url.Values{
		"settings-auth-type":     {"form"},
		"settings-auth-username": {r.cfg.Global["app_username"]},
		"settings-auth-password": {r.cfg.Global["app_password"]}, // Bazarr hashes it
		// Bazarr defaults its hostname to the container's, a random hex ID.
		// One like 367e56892588 reads back from its YAML config as a number
		// (infinity), and then every settings save fails validation.
		"settings-general-hostname": {"bazarr"},
	}
	fmt.Fprintf(out, "  login: %s\n", r.cfg.Global["app_username"])
	for _, id := range []string{"sonarr", "radarr"} {
		if !r.enabled(id) {
			continue
		}
		mf, _ := r.Stack.Catalog().Get(id)
		form.Set("settings-general-use_"+id, "true")
		form.Set("settings-"+id+"-ip", id)
		form.Set("settings-"+id+"-port", strconv.Itoa(mf.WebPort))
		form.Set("settings-"+id+"-apikey", r.cfg.Services[id].Values["api_key"])
		form.Set("settings-"+id+"-base_url", "")
		form.Set("settings-"+id+"-ssl", "false")
		fmt.Fprintf(out, "  connecting %s\n", mf.Name)
	}
	if err := postForm(ctx, a, form); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return r.subtitles(ctx, out, a)
}

func postForm(ctx context.Context, a api, form url.Values) error {
	return a.do(ctx, http.MethodPost, "/system/settings", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", nil)
}

func num(v any) float64 { f, _ := v.(float64); return f }

func strs(v any) []string {
	var out []string
	list, _ := v.([]any)
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (r *run) checkBazarr(ctx context.Context, c *checker) {
	a, err := r.bazarrClient()
	var s bazarrSettings
	if err == nil {
		err = a.get(ctx, "/system/settings", &s)
	}
	if err != nil {
		c.fail("its API doesn't answer: %v", err)
		return
	}
	sum := md5.Sum([]byte(r.cfg.Global["app_password"]))
	if s.Auth.Type != "form" || s.Auth.Username != r.cfg.Global["app_username"] || s.Auth.Password != hex.EncodeToString(sum[:]) {
		c.fail("its login isn't the app login (%s)", r.cfg.Global["app_username"])
	} else {
		c.good("login " + s.Auth.Username)
	}
	for _, id := range []string{"sonarr", "radarr"} {
		if !r.enabled(id) {
			continue
		}
		conn := s.Sonarr
		if id == "radarr" {
			conn = s.Radarr
		}
		mf, _ := r.Stack.Catalog().Get(id)
		if s.General["use_"+id] != true || conn.IP != id || conn.Port != mf.WebPort || conn.APIKey != r.cfg.Services[id].Values["api_key"] {
			c.fail("%s isn't connected", mf.Name)
		} else {
			c.good(mf.Name + " connected")
		}
	}
	r.checkSubtitles(ctx, c, a, s)
}
