package stack

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/empus/dockarr/internal/catalog"
	"go.yaml.in/yaml/v3"
)

// TestRealCatalogRenders renders the shipped catalog with its defaults.
// Run with -v to print the compose file.
func TestRealCatalogRenders(t *testing.T) {
	m, _, _ := setup(t)
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	m.cat = cat
	ctx := context.Background()
	p := plan(t, m)
	// The missing WireGuard key, the app login for every app that uses it,
	// and Tautulli's Plex server.
	got := map[string]bool{}
	for _, is := range p.Issues {
		got[is.Service] = true
	}
	if len(p.Issues) != 11 || !got["gluetun"] || !got["qbittorrent"] || !got["sonarr"] || !got["bazarr"] || !got["tautulli"] {
		t.Fatalf("default issues = %+v", p.Issues)
	}
	m.UpdateService(ctx, "gluetun", nil, map[string]string{"wireguard_private_key": "wgkey="})
	m.UpdateGlobal(ctx, map[string]string{"app_password": "pw", "plex_token": "plextoken", "plex_host": "192.168.1.5"})
	cfg, _ := m.Config(ctx)
	r := Render(cat, cfg, m.paths)
	if len(r.Issues) != 0 {
		t.Fatalf("issues = %+v", r.Issues)
	}
	out := string(r.File.Marshal())
	cfg, _ = m.Config(ctx)
	if key := cfg.Services["sonarr"].Values["api_key"]; key == "" || strings.Contains(out, key) || !strings.Contains(string(r.Secrets["unpackerr"]), key) {
		t.Error("Sonarr's API key must reach Unpackerr's env file and stay out of compose.yaml")
	}
	for _, want := range []string{
		`\"listen_port\":{{PORT}}`, // gluetun placeholder survives templating
		"8080:8080/tcp",            // qBittorrent's UI published by gluetun
		"RECYCLARR_API_KEY",        // generated secret lives in recyclarr's env file
		"SONARR__AUTH__APIKEY",     // Sonarr's key, in its env file
		"UN_SONARR_0_API_KEY",      // and Unpackerr's, taken from Sonarr's settings
	} {
		if !strings.Contains(out+string(r.Secrets["recyclarr"])+string(r.Secrets["sonarr"])+string(r.Secrets["unpackerr"]), want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out, "wgkey=") || strings.Contains(out, "plextoken") {
		t.Error("secret in compose file")
	}
	if env := string(r.Secrets["tautulli"]); !strings.Contains(env, "TAUTULLI_HTTP_PASSWORD='PBKDF2$sha256$") || strings.Contains(env, "=pw\n") {
		t.Errorf("Tautulli's password must be hashed:\n%s", env)
	}
	if testing.Verbose() {
		os.Stdout.Write(r.File.Marshal())
	}
}

// Recyclarr's config has the chosen profile, with sizes from the settings.
// Run with -v to print it.
func TestRecyclarrConfig(t *testing.T) {
	m, _, _ := setup(t)
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	m.cat = cat
	ctx := context.Background()
	render := func(values map[string]string) (string, []Issue) {
		t.Helper()
		m.UpdateService(ctx, "recyclarr", nil, values)
		cfg, _ := m.Config(ctx)
		r := Render(cat, cfg, m.paths)
		f, issues := string(r.Files["recyclarr"]["recyclarr.yml"]), r.IssuesFor(map[string]bool{"recyclarr": true})
		if len(issues) > 0 {
			return f, issues
		}
		var doc map[string]any
		if err := yaml.Unmarshal([]byte(f), &doc); err != nil || doc["sonarr"] == nil || doc["radarr"] == nil {
			t.Fatalf("recyclarr.yml isn't valid (%v):\n%s", err, f)
		}
		if testing.Verbose() {
			os.Stdout.WriteString(f)
		}
		return f, nil
	}

	f, issues := render(nil) // the defaults: Compact 1080p, 6 GB movies, 2 GB an hour of TV
	for _, want := range []string{
		"name: Compact 1080p",
		"{name: Bluray-1080p, min: 8.5, preferred: 25.6, max: 51.2}", // 6 GB over 2 hours
		"{name: WEBDL-1080p, min: 5.7, preferred: 17.1, max: 34.1}",  // 2 GB an hour
		"until_quality: Bluray-1080p",
		"api_key: !env_var RADARR_API_KEY",
	} {
		if !strings.Contains(f, want) {
			t.Errorf("compact recyclarr.yml lacks %q", want)
		}
	}
	if len(issues) != 0 || strings.Contains(f, "72dae194fc92bf828f32cde7744e51a1") {
		t.Errorf("compact: issues %v, or has a TRaSH profile:\n%s", issues, f)
	}

	f, _ = render(map[string]string{"quality": "trash"})
	if !strings.Contains(f, "trash_id: 72dae194fc92bf828f32cde7744e51a1") || strings.Contains(f, "Compact") {
		t.Errorf("TRaSH recyclarr.yml:\n%s", f)
	}

	if _, issues = render(map[string]string{"quality": "compact", "movie_size_gb": "0"}); len(issues) != 1 {
		t.Errorf("a 0 GB movie size: issues %v, want one", issues)
	}
	m.UpdateService(ctx, "recyclarr", nil, map[string]string{"movie_size_gb": "6"})

	// 4K and anime add TRaSH's profiles next to either 1080p profile, and
	// leave the sizes alone: Compact's are the same in every combination.
	compactSizes := "{name: Bluray-1080p, min: 8.5, preferred: 25.6, max: 51.2}"
	for _, quality := range []string{"compact", "trash"} {
		for _, uhd := range []bool{false, true} {
			for _, anime := range []bool{false, true} {
				name := fmt.Sprintf("%s, 4K %v, anime %v", quality, uhd, anime)
				f, issues := render(map[string]string{"quality": quality, "uhd": strconv.FormatBool(uhd), "anime": strconv.FormatBool(anime)})
				if len(issues) > 0 {
					t.Fatalf("%s: %v", name, issues)
				}
				want := map[string][]string{
					"sonarr": {"72dae194fc92bf828f32cde7744e51a1"}, // WEB-1080p
					"radarr": {"d1d67249d3890e49bc12e275d989a7e9"}, // HD Bluray + WEB
				}
				if quality == "compact" {
					want = map[string][]string{"sonarr": {"Compact 1080p"}, "radarr": {"Compact 1080p"}}
				}
				if uhd {
					want["sonarr"] = append(want["sonarr"], "d1498e7d189fbe6c7110ceaabb7473e6") // WEB-2160p
					want["radarr"] = append(want["radarr"], "64fb5f9858489bdac2af690e27c8f42f") // UHD Bluray + WEB
				}
				if anime {
					want["sonarr"] = append(want["sonarr"], "20e0fc959f1f1704bed501f23bdae76f") // [Anime] Remux-1080p
					want["radarr"] = append(want["radarr"], "722b624f9af1e492284c4bc842153a38") // [Anime] Remux-1080p
				}
				var doc map[string]map[string]struct {
					QualityDefinition struct{ Type string } `yaml:"quality_definition"`
					QualityProfiles   []struct {
						Name    string
						TrashID string `yaml:"trash_id"`
					} `yaml:"quality_profiles"`
				}
				if err := yaml.Unmarshal([]byte(f), &doc); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				for app, kind := range map[string]string{"sonarr": "series", "radarr": "movie"} {
					inst := doc[app][app]
					var got []string
					for _, p := range inst.QualityProfiles {
						got = append(got, cmp.Or(p.TrashID, p.Name))
					}
					if !slices.Equal(got, want[app]) || inst.QualityDefinition.Type != kind {
						t.Errorf("%s: %s has profiles %v and sizes %q, want %v and %q", name, app, got, inst.QualityDefinition.Type, want[app], kind)
					}
				}
				if strings.Contains(f, compactSizes) != (quality == "compact") || strings.Contains(f, "2160p,") {
					t.Errorf("%s: sizes changed:\n%s", name, f)
				}
			}
		}
	}
}
