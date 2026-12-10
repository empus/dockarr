package wiring

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Tracker overrides tag their tracker's torrents and get share-limit groups
// ahead of the preset's, in a stable order whatever order they were saved in.
func TestQbitManageTrackerOverrides(t *testing.T) {
	w, stk, dir := newTestWirer(t, &recDocker{})
	os.MkdirAll(filepath.Join(dir, "appdata", "qbit_manage"), 0o755)
	ctx := context.Background()
	render := func(values map[string]string) string {
		t.Helper()
		if err := stk.UpdateService(ctx, "qbit_manage", nil, values); err != nil {
			t.Fatal(err)
		}
		r, _ := w.start(ctx, func(_ context.Context, rel string) string { return rel })
		var out bytes.Buffer
		if err := r.wireQbitManage(ctx, &out); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(filepath.Join(dir, "appdata", "qbit_manage", "config.yml"))
		return string(raw)
	}
	limits := `[{"tracker":"tracker.zeta.example","ratio":1.5},` +
		`{"tracker":"alpha.example|alpha-cdn.example","minDays":10,"ratio":2,"maxDays":40}]`
	raw := render(map[string]string{"seeding": "balanced", "tracker_limits": limits})
	var cfg struct {
		Commands    map[string]any
		Tracker     map[string]map[string]any
		ShareLimits map[string]map[string]any `yaml:"share_limits"`
	}
	if err := yaml.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("config.yml isn't valid YAML: %v\n%s", err, raw)
	}
	if cfg.Tracker["alpha.example|alpha-cdn.example"]["tag"] != "alpha.example" ||
		cfg.Tracker["tracker.zeta.example"]["tag"] != "tracker.zeta.example" || cfg.Tracker["other"]["tag"] != "other" {
		t.Errorf("tracker section = %v", cfg.Tracker)
	}
	alpha, zeta := cfg.ShareLimits["tracker alpha.example|alpha-cdn.example"], cfg.ShareLimits["tracker tracker.zeta.example"]
	if alpha == nil || zeta == nil {
		t.Fatalf("override groups missing:\n%s", raw)
	}
	for _, c := range []struct {
		g    map[string]any
		want map[string]any
	}{
		{alpha, map[string]any{"priority": 1, "min_seeding_time": "10d", "max_ratio": 2, "max_seeding_time": "40d", "include_all_tags": []any{"alpha.example"}}},
		{zeta, map[string]any{"priority": 2, "min_seeding_time": "0d", "max_ratio": 1.5, "max_seeding_time": -1, "include_all_tags": []any{"tracker.zeta.example"}}},
		{cfg.ShareLimits["private"], map[string]any{"priority": 3}},
		{cfg.ShareLimits["public"], map[string]any{"priority": 4}},
	} {
		for k, v := range c.want {
			if got := c.g[k]; !equalYAML(got, v) {
				t.Errorf("%s = %v, want %v (group %v)", k, got, v, c.g)
			}
		}
		if c.g["cleanup"] != false || c.g["share_limit_action"] != "Stop" {
			t.Errorf("group may remove torrents: %v", c.g)
		}
	}
	// The same overrides in another order render the same file.
	again := render(map[string]string{"tracker_limits": `[{"tracker":"alpha.example|alpha-cdn.example","minDays":10,"ratio":2,"maxDays":40},{"tracker":"tracker.zeta.example","ratio":1.5}]`})
	if again != raw {
		t.Errorf("order changed the file:\n%s\n---\n%s", raw, again)
	}

	// Without a preset, the overrides alone are limited and nothing is
	// tagged private.
	raw = render(map[string]string{"seeding": "", "tracker_limits": `[{"tracker":"alpha.example"}]`})
	if !strings.Contains(raw, "share_limits: true") || strings.Contains(raw, "private_tag") || strings.Contains(raw, "  public:") {
		t.Errorf("overrides without a preset:\n%s", raw)
	}
	if !strings.Contains(raw, `  "tracker alpha.example":
    priority: 1
    include_all_tags: ["alpha.example"]
    categories: ["tv", "movies"]
    min_seeding_time: 0d
    max_ratio: -1
    max_seeding_time: -1
    share_limit_action: Stop`) {
		t.Errorf("override group:\n%s", raw)
	}
}

func equalYAML(got, want any) bool {
	g, _ := yaml.Marshal(got)
	w, _ := yaml.Marshal(want)
	return string(g) == string(w)
}
