package wiring

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// subtitlesWith runs the subtitle wiring against a fake Bazarr in the given
// state, with the given dockarr settings, and returns the fake afterwards.
func subtitlesWith(t *testing.T, form url.Values, profiles []map[string]any, values map[string]string) (*fakeBazarr, []Finding) {
	t.Helper()
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	if err := stk.UpdateService(ctx, "bazarr", nil, values); err != nil {
		t.Fatal(err)
	}
	bz := &fakeBazarr{form: form, profiles: profiles}
	srv := httptest.NewServer(bz)
	t.Cleanup(srv.Close)
	r, _ := w.start(ctx, nil)
	a := api{r.HTTP, srv.URL + "/api", "X-API-KEY", "bazarrkey"}
	var out bytes.Buffer
	if err := r.subtitles(ctx, &out, a); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	var s bazarrSettings
	a.get(ctx, "/system/settings", &s)
	var c checker
	r.checkSubtitles(ctx, &c, a, s)
	st, detail := c.result()
	return bz, []Finding{{Status: st, Detail: detail}}
}

func items(p map[string]any) string {
	var out []string
	for _, it := range p["items"].([]any) {
		m := it.(map[string]any)
		out = append(out, fmt.Sprintf("%v:%v:%v", m["id"], m["language"], m["hi"]))
	}
	return strings.Join(out, " ")
}

// Adding a language changes dockarr's default profile in place, so series
// already on it follow; the user's language and profile stay.
func TestSubtitleLanguagesChangeOwnProfile(t *testing.T) {
	form := url.Values{"languages-enabled": {"fr", "en"}, "settings-general-serie_default_enabled": {"true"},
		"settings-general-serie_default_profile": {"4"}, "settings-general-movie_default_enabled": {"true"},
		"settings-general-movie_default_profile": {"4"}}
	profiles := []map[string]any{
		{"profileId": 3, "name": "French", "items": []any{map[string]any{"id": 1, "language": "fr"}}},
		{"profileId": 4, "name": "English", "cutoff": 1, "items": []any{map[string]any{"id": 1, "language": "en", "hi": "True"}}},
	}
	bz, _ := subtitlesWith(t, form, profiles, map[string]string{"subtitle_languages": "es,en"})
	if got := bz.form["languages-enabled"]; !slices.Equal(got, []string{"en", "fr", "es"}) {
		t.Errorf("languages = %v", got)
	}
	if len(bz.profiles) != 2 || bz.profiles[0]["name"] != "French" {
		t.Fatalf("profiles = %v", bz.profiles)
	}
	p := bz.profiles[1]
	if p["profileId"] != 4.0 || p["name"] != "Spanish + English" || items(p) != "2:es:False 1:en:True" || p["cutoff"] != 1.0 {
		t.Errorf("profile = %v (%s)", p, items(p))
	}
	if bz.form.Get("settings-general-serie_default_profile") != "4" {
		t.Errorf("default moved: %v", bz.form)
	}
}

// A default profile the user chose stays; dockarr's profile is added beside
// it.
func TestSubtitleLanguagesKeepUserDefault(t *testing.T) {
	form := url.Values{"languages-enabled": {"fr"}, "settings-general-serie_default_enabled": {"true"},
		"settings-general-serie_default_profile": {"3"}, "settings-general-movie_default_enabled": {"true"},
		"settings-general-movie_default_profile": {"3"}}
	profiles := []map[string]any{{"profileId": 3, "name": "My subtitles", "items": []any{map[string]any{"id": 1, "language": "fr"}}}}
	bz, _ := subtitlesWith(t, form, profiles, map[string]string{"subtitle_languages": "en,de"})
	if len(bz.profiles) != 2 || bz.profiles[1]["name"] != "English + German" || items(bz.profiles[1]) != "1:en:False 2:de:False" {
		t.Errorf("profiles = %v", bz.profiles)
	}
	if bz.form.Get("settings-general-serie_default_profile") != "3" || bz.form.Get("settings-general-movie_default_profile") != "3" {
		t.Errorf("the user's default changed: %v", bz.form)
	}
}

// A profile with the new name is used as it is, and defaults on another of
// dockarr's profiles move to it.
func TestSubtitleLanguagesExistingProfile(t *testing.T) {
	form := url.Values{"languages-enabled": {"en", "es"}, "settings-general-serie_default_enabled": {"true"},
		"settings-general-serie_default_profile": {"1"}}
	profiles := []map[string]any{
		{"profileId": 1, "name": "English", "items": []any{map[string]any{"id": 1, "language": "en"}}},
		{"profileId": 2, "name": "English + Spanish", "items": []any{map[string]any{"id": 7, "language": "en", "forced": "True"}}},
	}
	bz, findings := subtitlesWith(t, form, profiles, map[string]string{"subtitle_languages": "en,es"})
	if bz.form.Get("settings-general-serie_default_profile") != "2" || bz.form.Get("settings-general-movie_default_profile") != "2" {
		t.Errorf("defaults = %v", bz.form)
	}
	if items(bz.profiles[1]) != "7:en:<nil>" || bz.saves != 1 || bz.form["languages-profiles"] != nil {
		t.Errorf("an existing profile was changed: %v (%d saves)", bz.profiles, bz.saves)
	}
	if findings[0].Status != OK {
		t.Errorf("check = %v", findings)
	}
}

// Languages the free providers serve poorly are pointed out until there's
// an OpenSubtitles.com login.
func TestSubtitleLanguagesPoorlyServed(t *testing.T) {
	_, findings := subtitlesWith(t, nil, nil, map[string]string{"subtitle_languages": "en,is"})
	if f := findings[0]; f.Status != Warn || !strings.Contains(f.Detail, "Icelandic (TV and movies)") || !strings.Contains(f.Detail, "English + Icelandic subtitles") {
		t.Errorf("check = %+v", f)
	}
	_, findings = subtitlesWith(t, nil, nil, map[string]string{"subtitle_languages": "en,is", "opensubtitles_username": "me", "opensubtitles_password": "pw"})
	if f := findings[0]; f.Status != OK {
		t.Errorf("with OpenSubtitles.com: %+v", f)
	}
}

// Bazarr v1.6.3 calls Gestdown Subvault, and renames it in the settings when
// it starts: dockarr turns on and checks for the name its version uses.
func TestSubtitleProvidersRenamed(t *testing.T) {
	for _, c := range []struct {
		version, have, want string
	}{
		{"v1.6.2", "", "gestdown"},
		{"v1.6.3", "", "subvault"},
		{"1.7.0", "subvault", "subvault"}, // renamed at the upgrade: nothing to add
		{"dev", "", "gestdown"},           // unreadable counts as older
	} {
		w, _, _ := newTestWirer(t, &recDocker{})
		ctx := context.Background()
		bz := &fakeBazarr{version: c.version, form: url.Values{}}
		if c.have != "" {
			bz.form["settings-general-enabled_providers"] = []string{"embeddedsubtitles", c.have, "tvsubtitles", "yifysubtitles"}
		}
		srv := httptest.NewServer(bz)
		r, _ := w.start(ctx, nil)
		a := api{r.HTTP, srv.URL + "/api", "X-API-KEY", "bazarrkey"}
		var out bytes.Buffer
		if err := r.subtitles(ctx, &out, a); err != nil {
			t.Fatalf("%s: %v\n%s", c.version, err, out.String())
		}
		got := bz.form["settings-general-enabled_providers"]
		if !slices.Contains(got, c.want) || slices.Contains(got, map[string]string{"gestdown": "subvault", "subvault": "gestdown"}[c.want]) {
			t.Errorf("%s: providers %v, want %s", c.version, got, c.want)
		}
		var s bazarrSettings
		a.get(ctx, "/system/settings", &s)
		var ch checker
		r.checkSubtitles(ctx, &ch, a, s)
		if len(ch.bad) > 0 {
			t.Errorf("%s: check %v", c.version, ch.bad)
		}
		srv.Close()
	}
}

// Bazarr v1.6.3 stores the login password as a salted PBKDF2 hash, and
// upgrades an older MD5 one on the next login; both are the app login.
func TestBazarrPassword(t *testing.T) {
	for _, c := range []struct {
		pw, stored string
		want       bool
	}{
		{"pw", md5hex("pw"), true},
		{"other", md5hex("pw"), false},
		{"pw", "pbkdf2:sha256:1000$Ab12cd$d2496a282a41c2686de680aff305d50949f35112eb68224b7ad86657709f2805", true},
		{"other", "pbkdf2:sha256:1000$Ab12cd$d2496a282a41c2686de680aff305d50949f35112eb68224b7ad86657709f2805", false},
		{"pw", "scrypt:32768:8:1$Ab12cd$d2496a28", false},
		{"pw", "pbkdf2:sha256:0$Ab12cd$x", false},
		{"pw", "", false},
	} {
		if got := bazarrPassword(c.pw, c.stored); got != c.want {
			t.Errorf("%q against %q = %v", c.pw, c.stored, got)
		}
	}
}
