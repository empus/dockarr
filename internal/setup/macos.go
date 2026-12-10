package setup

import (
	"regexp"
	"strconv"
	"strings"
)

// macOS support: dockarr runs natively next to Docker Desktop, so the
// machine is the Mac itself. The NAS is mounted the macOS way (into
// /Volumes, as Finder does), not through /etc/fstab.

var lsofPort = regexp.MustCompile(`:(\d+) \(LISTEN\)`)

var lsofUDPPort = regexp.MustCompile(`UDP \S*:(\d+)\s*$`)

// lsofUDP returns the UDP ports in `lsof -iUDP` output.
func lsofUDP(out string) map[int]bool {
	ports := map[int]bool{}
	for _, l := range strings.Split(out, "\n") {
		if m := lsofUDPPort.FindStringSubmatch(l); m != nil {
			p, _ := strconv.Atoi(m[1])
			ports[p] = true
		}
	}
	return ports
}

// lsofListening returns the TCP ports in `lsof -iTCP -sTCP:LISTEN` output.
func lsofListening(out string) map[int]bool {
	ports := map[int]bool{}
	for _, m := range lsofPort.FindAllStringSubmatch(out, -1) {
		p, _ := strconv.Atoi(m[1])
		ports[p] = true
	}
	return ports
}

// macMount finds dir in macOS `mount` output ("src on /path (type, …)") and
// returns its source and filesystem type.
func macMount(out, dir string) (src, fstype string, ok bool) {
	for _, l := range strings.Split(out, "\n") {
		src, rest, found := strings.Cut(l, " on ")
		i := strings.LastIndex(rest, " (")
		if !found || i < 0 || rest[:i] != dir {
			continue
		}
		fstype, _, _ = strings.Cut(rest[i+2:], ",")
		return src, strings.TrimSuffix(fstype, ")"), true
	}
	return "", "", false
}

// macMountPoint returns where src is mounted, if it is.
func macMountPoint(out, src string) string {
	for _, l := range strings.Split(out, "\n") {
		s, rest, found := strings.Cut(l, " on ")
		if i := strings.LastIndex(rest, " ("); found && i > 0 && s == src {
			return rest[:i]
		}
	}
	return ""
}
