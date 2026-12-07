package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestSettingsHaveAHome checks that every shared setting can be changed in
// two places: in one group of the web UI's shared settings
// (settingGroups.ts, shown on the Stack page and the Storage and Backups
// pages), and in Setup (a step's form in steps.ts, or a Setup panel).
func TestSettingsHaveAHome(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	web := filepath.Join("..", "..", "web", "src", "features")
	read := func(path string) string {
		b, err := os.ReadFile(filepath.Join(web, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	quoted := regexp.MustCompile(`'([a-z0-9_]+)'`)
	inLists := func(src, field string) map[string]int {
		out := map[string]int{}
		for _, list := range regexp.MustCompile(field+`: \[([^\]]*)\]`).FindAllStringSubmatch(src, -1) {
			for _, k := range quoted.FindAllStringSubmatch(list[1], -1) {
				out[k[1]]++
			}
		}
		return out
	}

	groups := inLists(read("stack/settingGroups.ts"), "keys")
	setup := inLists(read("setup/steps.ts"), "global")
	panels, _ := filepath.Glob(filepath.Join(web, "setup", "*Panel.tsx"))
	for _, p := range panels {
		b, _ := os.ReadFile(p)
		for _, k := range regexp.MustCompile(`key === '([a-z0-9_]+)'`).FindAllStringSubmatch(string(b), -1) {
			setup[k[1]]++
		}
	}
	for _, s := range c.Global {
		switch groups[s.Key] {
		case 0:
			t.Errorf("%s isn't in any group in settingGroups.ts", s.Key)
		case 1:
		default:
			t.Errorf("%s is in more than one group in settingGroups.ts", s.Key)
		}
		if setup[s.Key] == 0 {
			t.Errorf("%s isn't in any Setup step's form (steps.ts) or Setup panel", s.Key)
		}
	}
}
