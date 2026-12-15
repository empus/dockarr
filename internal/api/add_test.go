package api

import (
	"slices"
	"testing"
)

// The title lookup, the profiles and the monitored list take the app, so it reaches Sonarr
// or Radarr instead of arriving empty (an app that's "off").
func TestAddParams(t *testing.T) {
	paths := New(Deps{}).OpenAPI().Paths
	for path, want := range map[string][]string{
		"/api/downloads/lookup":    {"app", "term"},
		"/api/downloads/profiles":  {"app"},
		"/api/downloads/monitored": {"app"},
	} {
		var got []string
		for _, p := range paths[path].Get.Parameters {
			got = append(got, p.Name)
		}
		for _, name := range want {
			if !slices.Contains(got, name) {
				t.Errorf("%s takes %v, missing %q", path, got, name)
			}
		}
	}
}
