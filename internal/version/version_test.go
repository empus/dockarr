package version

import "testing"

func TestLatest(t *testing.T) {
	for _, c := range []struct {
		current string
		tags    []string
		want    string
	}{
		{"4.0.20.3014-ls8", []string{"latest", "develop", "4.0.20.3014-ls7", "4.0.21.3020-ls9", "4.0.21.3020-ls10", "version-4.0.22.1", "4.1.0.1-develop-ls3"}, "4.0.21.3020-ls10"},
		{"1.43.6.11212-fa660d0cd-ls336", []string{"1.43.7.11300-0b1c2d3e4-ls337", "1.43.6.11212-fa660d0cd-ls335"}, "1.43.7.11300-0b1c2d3e4-ls337"},
		{"v3.41.3", []string{"v3.41.10", "v4.0.0-beta1", "3.42.0", "v3.9.9"}, "v3.41.10"},
		{"5.3.1_v2.1.3-ls491", []string{"5.3.2_v2.1.3-ls492", "5.3.1_v2.1.4-ls491"}, "5.3.2_v2.1.3-ls492"},
		{"2026.11.3-arm64", []string{"2026.12.0-arm64", "2026.12.1"}, "2026.12.0-arm64"},
		{"9.0.0", []string{"8.9.9", "9.0.0"}, ""},
	} {
		if got := Latest(c.current, c.tags); got != c.want {
			t.Errorf("Latest(%s) = %q, want %q", c.current, got, c.want)
		}
	}
	if !Major("v3.41.3", "v4.0.0") || Major("4.0.20.3014-ls8", "4.0.21.3020-ls9") {
		t.Error("Major")
	}
}
