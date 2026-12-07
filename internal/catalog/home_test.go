package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestSettingsHaveAHome checks that the web UI's Settings page can change
// every shared setting: each is in some step's form in steps.ts, which the
// guided setup walks through and the Settings sections show.
func TestSettingsHaveAHome(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "features", "setup", "steps.ts"))
	if err != nil {
		t.Fatal(err)
	}
	inForms := map[string]bool{}
	for _, list := range regexp.MustCompile(`global: \[([^\]]*)\]`).FindAllStringSubmatch(string(src), -1) {
		for _, k := range regexp.MustCompile(`'([a-z0-9_]+)'`).FindAllStringSubmatch(list[1], -1) {
			inForms[k[1]] = true
		}
	}
	for _, s := range c.Global {
		if !inForms[s.Key] {
			t.Errorf("%s isn't in any Settings form (web/src/features/setup/steps.ts)", s.Key)
		}
	}
}
