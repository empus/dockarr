package catalog

import (
	"slices"
	"strings"
	"testing"
)

// TestEmbeddedCatalog checks the shipped manifests beyond what Load enforces.
func TestEmbeddedCatalog(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Services) != 20 {
		t.Errorf("got %d services, want 20", len(c.Services))
	}
	hostPorts := map[int]string{}
	for _, m := range c.Services {
		if m.Description == "" {
			t.Errorf("%s: missing description", m.ID)
		}
		for _, tag := range []string{m.Tag, m.ARM64Tag} {
			if tag == "latest" || strings.Contains(tag, "develop") {
				t.Errorf("%s: tag %q must be a pinned release", m.ID, tag)
			}
		}
		if m.WebPort != 0 && !slices.ContainsFunc(m.Ports, func(p Port) bool { return p.Container == m.WebPort }) {
			t.Errorf("%s: web_port %d is not published", m.ID, m.WebPort)
		}
		for _, p := range m.Ports {
			if other, dup := hostPorts[p.Host]; dup {
				t.Errorf("%s: default host port %d clashes with %s", m.ID, p.Host, other)
			}
			hostPorts[p.Host] = m.ID
		}
	}
}

func TestLoadRejectsBadManifests(t *testing.T) {
	for name, manifest := range map[string]string{
		"unknown field": "id: x\nname: X\ncategory: media\nimage: i\ntag: t\nbogus: 1\n",
		"id mismatch":   "id: y\nname: X\ncategory: media\nimage: i\ntag: t\n",
		"bad category":  "id: x\nname: X\ncategory: nope\nimage: i\ntag: t\n",
		"unknown dep":   "id: x\nname: X\ncategory: media\nimage: i\ntag: t\nrequires: [ghost]\n",
		"bad template":  "id: x\nname: X\ncategory: media\nimage: i\ntag: t\nenv: {A: '{{ nope }}'}\n",
		"bad volume":    "id: x\nname: X\ncategory: media\nimage: i\ntag: t\nvolumes: [{source: relative, target: /c}]\n",
		"file escapes":  "id: x\nname: X\ncategory: media\nimage: i\ntag: t\nvolumes: [{source: appdata, target: /c}]\nfiles: [{path: ../x, content: y}]\n",
		"file no data":  "id: x\nname: X\ncategory: media\nimage: i\ntag: t\nfiles: [{path: x, content: y}]\n",
		"enum default":  "id: x\nname: X\ncategory: media\nimage: i\ntag: t\nsettings: [{key: a, label: A, type: enum, options: [b], default: c}]\n",
	} {
		_, err := LoadFS(fsWith(manifest))
		if err == nil {
			t.Errorf("%s: loaded without error", name)
		}
	}
}

// An image with a separate arm64 build runs it on arm64 hosts.
func TestTagFor(t *testing.T) {
	m := Manifest{Image: "ghcr.io/x/app", Tag: "1.2", ARM64Tag: "1.2-arm64"}
	if got := m.TagFor("arm64"); got != "1.2-arm64" {
		t.Errorf("arm64: %s", got)
	}
	if got := m.TagFor("amd64"); got != "1.2" {
		t.Errorf("amd64: %s", got)
	}
	if got := (&Manifest{Image: "i", Tag: "t"}).TagFor("arm64"); got != "t" {
		t.Errorf("no arm64 tag: %s", got)
	}
}

func TestParseTrackerLimits(t *testing.T) {
	good := `[{"tracker":"tracker.example.org|tleech","minDays":10,"ratio":1.5,"maxDays":30},{"tracker":"other.example"}]`
	list, err := ParseTrackerLimits(good)
	if err != nil || len(list) != 2 || *list[0].Ratio != 1.5 || list[1].Ratio != nil || list[1].MaxDays != nil {
		t.Fatalf("%v, %v", list, err)
	}
	for _, bad := range []string{
		`{"tracker":"x"}`,
		`[{"tracker":"x","bogus":1}]`,
		`[{"tracker":"Tracker.Example"}]`,
		`[{"tracker":"a b"}]`,
		`[{"tracker":"x|"}]`,
		`[{"tracker":"other"}]`,
		`[{"tracker":"x"},{"tracker":"y|x"}]`,
		`[{"tracker":"x","minDays":400}]`,
		`[{"tracker":"x","ratio":0}]`,
		`[{"tracker":"x","maxDays":0}]`,
		`[{"tracker":"x","minDays":10,"maxDays":5}]`,
	} {
		if err := Validate(Setting{Type: TypeTrackerLimits}, bad); err == nil {
			t.Errorf("%s: accepted", bad)
		}
	}
}
