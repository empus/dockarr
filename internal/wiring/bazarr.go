package wiring

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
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

// Subtitles are English for now, from providers that need no account, plus
// OpenSubtitles.com when its login is set.
const (
	subtitleLanguage = "en"
	subtitleProfile  = "English"
)

var freeProviders = []string{"embeddedsubtitles", "gestdown", "tvsubtitles", "yifysubtitles"}

// providers are the subtitle providers dockarr turns on (a new slice).
func (r *run) providers() []string {
	out := slices.Clone(freeProviders)
	if r.cfg.Services["bazarr"].Values["opensubtitles_username"] != "" {
		out = append(out, "opensubtitlescom")
	}
	return out
}

type bazarrLanguage struct {
	Code    string `json:"code2"`
	Enabled bool   `json:"enabled"`
}

// subtitles turns on English, adds an English language profile used by
// default for new series and movies, and turns on the providers. Bazarr
// replaces its whole language and profile lists on save, so dockarr sends
// back what's there with its additions, and never removes anything.
func (r *run) subtitles(ctx context.Context, out io.Writer, a api) error {
	var s bazarrSettings
	var langs []bazarrLanguage
	var profiles []map[string]any
	if err := errors.Join(a.get(ctx, "/system/settings", &s), a.get(ctx, "/system/languages", &langs),
		a.get(ctx, "/system/languages/profiles", &profiles)); err != nil {
		return err
	}
	form := url.Values{}
	if !slices.Contains(enabledLanguages(langs), subtitleLanguage) {
		form["languages-enabled"] = append(enabledLanguages(langs), subtitleLanguage)
	}
	id := profileID(profiles, subtitleProfile)
	if id == 0 {
		for _, p := range profiles {
			id = max(id, int(num(p["profileId"])))
		}
		id++
		profiles = append(profiles, map[string]any{
			"profileId": id, "name": subtitleProfile, "cutoff": nil, "tag": nil, "originalFormat": false,
			"mustContain": []string{}, "mustNotContain": []string{},
			"items": []map[string]any{{"id": 1, "language": subtitleLanguage, "audio_exclude": "False",
				"audio_only_include": "False", "hi": "False", "forced": "False"}},
		})
		b, _ := json.Marshal(profiles)
		form.Set("languages-profiles", string(b))
		fmt.Fprintln(out, "  adding the English subtitle profile")
	}
	for _, kind := range []string{"serie", "movie"} {
		if s.General[kind+"_default_enabled"] != true {
			form.Set("settings-general-"+kind+"_default_enabled", "true")
			form.Set("settings-general-"+kind+"_default_profile", strconv.Itoa(id))
		}
	}
	have := strs(s.General["enabled_providers"])
	enabled := slices.Clone(have)
	for _, p := range r.providers() {
		if !slices.Contains(enabled, p) {
			enabled = append(enabled, p)
		}
	}
	if len(enabled) > len(have) {
		form["settings-general-enabled_providers"] = enabled
	}
	if user := r.cfg.Services["bazarr"].Values["opensubtitles_username"]; user != "" {
		form.Set("settings-opensubtitlescom-username", user)
		form.Set("settings-opensubtitlescom-password", r.cfg.Services["bazarr"].Values["opensubtitles_password"])
	}
	fmt.Fprintf(out, "  English subtitles from %s\n", strings.Join(r.providers(), ", "))
	if len(form) == 0 {
		return nil
	}
	if err := postForm(ctx, a, form); err != nil {
		return fmt.Errorf("subtitle settings: %w", err)
	}
	return nil
}

func enabledLanguages(langs []bazarrLanguage) []string {
	var out []string
	for _, l := range langs {
		if l.Enabled {
			out = append(out, l.Code)
		}
	}
	return out
}

func profileID(profiles []map[string]any, name string) int {
	for _, p := range profiles {
		if p["name"] == name {
			return int(num(p["profileId"]))
		}
	}
	return 0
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

func (r *run) checkSubtitles(ctx context.Context, c *checker, a api, s bazarrSettings) {
	var profiles []map[string]any
	if err := a.get(ctx, "/system/languages/profiles", &profiles); err != nil {
		c.fail("subtitle profiles: %v", err)
		return
	}
	if profileID(profiles, subtitleProfile) == 0 {
		c.fail("no English subtitle profile")
		return
	}
	if s.General["serie_default_enabled"] != true || s.General["movie_default_enabled"] != true {
		c.fail("new series and movies get no subtitle profile")
	}
	var res struct {
		Data []struct{ Name, Status string }
	}
	if err := a.get(ctx, "/providers", &res); err != nil {
		c.fail("subtitle providers: %v", err)
		return
	}
	var names []string
	for _, p := range res.Data {
		names = append(names, p.Name)
		if p.Status != "Good" {
			c.caution("subtitle provider %s: %s", p.Name, p.Status)
		}
	}
	if missing := slices.DeleteFunc(r.providers(), func(p string) bool { return slices.Contains(names, p) }); len(missing) > 0 {
		c.fail("subtitle providers off: %s", strings.Join(missing, ", "))
		return
	}
	c.good("English subtitles from " + strings.Join(names, ", "))
}
