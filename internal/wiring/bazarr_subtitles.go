package wiring

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Subtitles come in the chosen languages (English by default) from
// providers that need no account, plus OpenSubtitles.com when its login is
// set. Bazarr v1.6.3 renamed Gestdown to Subvault, renaming it in the
// settings when it starts.
var freeProviders = []string{"embeddedsubtitles", "gestdown", "tvsubtitles", "yifysubtitles"}

// freeTV and freeMovies are the languages, by Bazarr's codes, that the
// free providers other than embedded subtitles serve (Bazarr v1.6.2):
// Gestdown and TVsubtitles for TV, YIFY Subtitles for movies.
var (
	freeTV = strings.Fields("ar az bg bn bs ca cs da de el en es eu fa fi fr gl he hr hu hy id it ja ko mk ms nl no " +
		"pb pl pt ro ru sk sl sq sr sv th tr uk vi zh")
	freeMovies = strings.Fields("ar bg bn cs da de el en es fa fi fr he hr hu id it ja ko lt mk ms nl no pb pl pt ro " +
		"ru sl sq sr sv th tr ur vi zh")
)

// providers are the subtitle providers dockarr turns on (a new slice), by
// the names of the running Bazarr's version.
func (r *run) providers(ctx context.Context, a api) []string {
	out := slices.Clone(freeProviders)
	if bazarrAtLeast(ctx, a, 1, 6, 3) {
		out[slices.Index(out, "gestdown")] = "subvault"
	}
	if r.cfg.Services["bazarr"].Values["opensubtitles_username"] != "" {
		out = append(out, "opensubtitlescom")
	}
	return out
}

// bazarrAtLeast reports whether Bazarr is at least the given version. A
// version it can't read counts as older.
func bazarrAtLeast(ctx context.Context, a api, want ...int) bool {
	var st struct {
		Data struct {
			Version string `json:"bazarr_version"`
		}
	}
	if a.get(ctx, "/system/status", &st) != nil {
		return false
	}
	var have []int
	for _, p := range strings.Split(strings.TrimPrefix(st.Data.Version, "v"), ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return false
		}
		have = append(have, n)
	}
	return slices.Compare(have, want) >= 0
}

// subtitleCodes are the chosen languages by Bazarr's codes, the first
// preferred.
func (r *run) subtitleCodes() []string {
	return strings.Split(cmp.Or(r.cfg.Services["bazarr"].Values["subtitle_languages"], "en"), ",")
}

type bazarrLanguage struct {
	Name    string `json:"name"`
	Code    string `json:"code2"`
	Enabled bool   `json:"enabled"`
}

// profileName names dockarr's profile after its languages, e.g. "English +
// Spanish", in Bazarr's names for them.
func profileName(langs []bazarrLanguage, codes []string) (string, error) {
	names := make([]string, len(codes))
	for i, c := range codes {
		j := slices.IndexFunc(langs, func(l bazarrLanguage) bool { return l.Code == c })
		if j < 0 {
			return "", fmt.Errorf("Bazarr has no subtitle language %q", c)
		}
		names[i] = langs[j].Name
	}
	return strings.Join(names, " + "), nil
}

func profileItems(p map[string]any) []map[string]any {
	var out []map[string]any
	list, _ := p["items"].([]any)
	for _, it := range list {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// ownProfile reports whether a profile is one dockarr makes: named after
// its languages, in order, like "English" or "English + Spanish".
func ownProfile(p map[string]any, langs []bazarrLanguage) bool {
	var codes []string
	for _, it := range profileItems(p) {
		codes = append(codes, str(it["language"]))
	}
	name, err := profileName(langs, codes)
	return len(codes) > 0 && err == nil && p["name"] == name
}

func profileByID(profiles []map[string]any, id int) map[string]any {
	for _, p := range profiles {
		if int(num(p["profileId"])) == id {
			return p
		}
	}
	return nil
}

func profileID(profiles []map[string]any, name string) int {
	for _, p := range profiles {
		if p["name"] == name {
			return int(num(p["profileId"]))
		}
	}
	return 0
}

// setProfileLanguages gives a profile the languages, in order, keeping the
// settings of items it had for them and a cutoff that still applies.
func setProfileLanguages(p map[string]any, codes []string) {
	old := profileItems(p)
	next := 0
	for _, it := range old {
		next = max(next, intValue(it["id"]))
	}
	items := make([]map[string]any, len(codes))
	ids := map[int]bool{65535: true} // 65535 is Bazarr's "any language" cutoff
	for i, c := range codes {
		if j := slices.IndexFunc(old, func(it map[string]any) bool { return it["language"] == c }); j >= 0 {
			items[i] = old[j]
		} else {
			next++
			items[i] = map[string]any{"id": next, "language": c, "audio_exclude": "False",
				"audio_only_include": "False", "hi": "False", "forced": "False"}
		}
		ids[intValue(items[i]["id"])] = true
	}
	if p["cutoff"] != nil && !ids[intValue(p["cutoff"])] {
		p["cutoff"] = nil
	}
	p["items"] = items
}

// subtitles turns on the chosen languages and gives new series and movies
// a profile of them by default. dockarr's profile is the one named after
// its languages: one with the new name is used as it is; otherwise the
// default profile, when it's dockarr's, is renamed and given the new
// languages, so series already on it follow; otherwise a new one is added.
// Defaults that are off, missing or on another of dockarr's profiles move
// to it; one the user chose stays. Bazarr replaces its whole language and
// profile lists on save, so dockarr sends back what's there with its
// changes, and never removes anything.
func (r *run) subtitles(ctx context.Context, out io.Writer, a api) error {
	var s bazarrSettings
	var langs []bazarrLanguage
	var profiles []map[string]any
	if err := errors.Join(a.get(ctx, "/system/settings", &s), a.get(ctx, "/system/languages", &langs),
		a.get(ctx, "/system/languages/profiles", &profiles)); err != nil {
		return err
	}
	codes := r.subtitleCodes()
	name, err := profileName(langs, codes)
	if err != nil {
		return err
	}
	form := url.Values{}
	var enabled []string
	for _, l := range langs {
		if l.Enabled {
			enabled = append(enabled, l.Code)
		}
	}
	if missing := slices.DeleteFunc(slices.Clone(codes), func(c string) bool { return slices.Contains(enabled, c) }); len(missing) > 0 {
		form["languages-enabled"] = append(enabled, missing...)
	}

	id := profileID(profiles, name)
	if id == 0 {
		cur := profileByID(profiles, int(num(s.General["serie_default_profile"])))
		if s.General["serie_default_enabled"] == true && cur != nil && ownProfile(cur, langs) {
			id = int(num(cur["profileId"]))
			fmt.Fprintf(out, "  changing the %s subtitle profile to %s\n", cur["name"], name)
			cur["name"] = name
			setProfileLanguages(cur, codes)
		} else {
			for _, p := range profiles {
				id = max(id, int(num(p["profileId"])))
			}
			id++
			p := map[string]any{"profileId": id, "name": name, "cutoff": nil, "tag": nil, "originalFormat": false,
				"mustContain": []string{}, "mustNotContain": []string{}}
			setProfileLanguages(p, codes)
			profiles = append(profiles, p)
			fmt.Fprintf(out, "  adding the %s subtitle profile\n", name)
		}
		b, _ := json.Marshal(profiles)
		form.Set("languages-profiles", string(b))
	}
	for _, kind := range []string{"serie", "movie"} {
		cur := int(num(s.General[kind+"_default_profile"]))
		p := profileByID(profiles, cur)
		if s.General[kind+"_default_enabled"] != true || p == nil || (cur != id && ownProfile(p, langs)) {
			form.Set("settings-general-"+kind+"_default_enabled", "true")
			form.Set("settings-general-"+kind+"_default_profile", strconv.Itoa(id))
		}
	}
	have := strs(s.General["enabled_providers"])
	on := slices.Clone(have)
	providers := r.providers(ctx, a)
	for _, p := range providers {
		if !slices.Contains(on, p) {
			on = append(on, p)
		}
	}
	if len(on) > len(have) {
		form["settings-general-enabled_providers"] = on
	}
	if user := r.cfg.Services["bazarr"].Values["opensubtitles_username"]; user != "" {
		form.Set("settings-opensubtitlescom-username", user)
		form.Set("settings-opensubtitlescom-password", r.cfg.Services["bazarr"].Values["opensubtitles_password"])
	}
	fmt.Fprintf(out, "  %s subtitles from %s\n", name, strings.Join(providers, ", "))
	if len(form) == 0 {
		return nil
	}
	if err := postForm(ctx, a, form); err != nil {
		return fmt.Errorf("subtitle settings: %w", err)
	}
	return nil
}

// poorlyServed lists the chosen languages that the free providers (other
// than subtitles inside the files) serve for TV or movies only, or not at
// all, e.g. "Icelandic (TV and movies)".
func poorlyServed(langs []bazarrLanguage, codes []string) []string {
	var out []string
	for _, c := range codes {
		var gaps []string
		if !slices.Contains(freeTV, c) {
			gaps = append(gaps, "TV")
		}
		if !slices.Contains(freeMovies, c) {
			gaps = append(gaps, "movies")
		}
		if len(gaps) > 0 {
			n, _ := profileName(langs, []string{c})
			out = append(out, fmt.Sprintf("%s (%s)", cmp.Or(n, c), strings.Join(gaps, " and ")))
		}
	}
	return out
}

func (r *run) checkSubtitles(ctx context.Context, c *checker, a api, s bazarrSettings) {
	var profiles []map[string]any
	var langs []bazarrLanguage
	if err := errors.Join(a.get(ctx, "/system/languages/profiles", &profiles), a.get(ctx, "/system/languages", &langs)); err != nil {
		c.fail("subtitle profiles: %v", err)
		return
	}
	codes := r.subtitleCodes()
	name, err := profileName(langs, codes)
	if err != nil {
		c.fail("%v", err)
		return
	}
	if profileID(profiles, name) == 0 {
		c.fail("no %s subtitle profile", name)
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
	if missing := slices.DeleteFunc(r.providers(ctx, a), func(p string) bool { return slices.Contains(names, p) }); len(missing) > 0 {
		c.fail("subtitle providers off: %s", strings.Join(missing, ", "))
		return
	}
	c.good(name + " subtitles from " + strings.Join(names, ", "))
	if poor := poorlyServed(langs, codes); len(poor) > 0 && r.cfg.Services["bazarr"].Values["opensubtitles_username"] == "" {
		c.caution("no source without an account for %s, only subtitles inside the files. Add an OpenSubtitles.com login for more.",
			strings.Join(poor, ", "))
	}
}
