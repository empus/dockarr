package stack

import "testing"

func TestPatchINI(t *testing.T) {
	p := INIPatch{Section: "misc", Set: map[string]string{"port": "8085", "skip": ""}, Add: map[string]string{"host_whitelist": "gluetun,sabnzbd"}}
	for name, c := range map[string]struct{ in, want string }{
		"new file":   {"", "[misc]\nport = 8085\nhost_whitelist = gluetun, sabnzbd\n"},
		"no section": {"[other]\na = 1\n", "[other]\na = 1\n[misc]\nport = 8085\nhost_whitelist = gluetun, sabnzbd\n"},
		"update": {
			"__version__ = 19\n[misc]\nhost_whitelist = sabnzbd,\nport = 8080\napi_key = k\n[[sub]]\nport = 1\n[logging]\nport = 2\n",
			"__version__ = 19\n[misc]\nhost_whitelist = sabnzbd, gluetun\nport = 8085\napi_key = k\n[[sub]]\nport = 1\n[logging]\nport = 2\n",
		},
		"unchanged": {"[misc]\nport = 8085\nhost_whitelist = Gluetun, sabnzbd\n", "[misc]\nport = 8085\nhost_whitelist = Gluetun, sabnzbd\n"},
	} {
		if got := string(patchINI([]byte(c.in), p)); got != c.want {
			t.Errorf("%s:\ngot  %q\nwant %q", name, got, c.want)
		}
	}
}
