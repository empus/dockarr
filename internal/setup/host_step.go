package setup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/stack"
)

const gib = 1 << 30

func (s *Service) checkHost(ctx context.Context, w io.Writer, e *env) []Check {
	out := []Check{
		s.versionCheck(ctx, w, "docker", "Docker Engine", 24, "version", "--format", "{{.Server.Version}}"),
		s.versionCheck(ctx, w, "compose", "Docker Compose", 2, "compose", "version", "--short"),
	}

	cpu := Check{ID: "cpu", Label: "CPU cores"}
	mem := Check{ID: "memory", Label: "Memory"}
	platform := Check{ID: "platform", Label: "Platform"}
	root := "/"
	if info, err := s.docker.Run(ctx, w, "info", "--format", "{{.NCPU}}|{{.MemTotal}}|{{.DockerRootDir}}|{{.OperatingSystem}}"); err != nil {
		cpu.Status, cpu.Detail = Fail, err.Error()
		mem.Status, mem.Detail = Skip, "unknown"
		platform.Status, platform.Detail = Skip, "unknown"
	} else {
		f := strings.SplitN(strings.TrimSpace(info), "|", 4)
		for len(f) < 4 {
			f = append(f, "")
		}
		n, _ := strconv.Atoi(f[0])
		bytes, _ := strconv.ParseInt(f[1], 10, 64)
		if f[2] != "" {
			root = f[2]
		}
		platform = s.platformCheck(f[3])
		cpu.Status, cpu.Detail = grade(float64(n), 4, 2), fmt.Sprintf("%d (4 recommended)", n)
		gb := float64(bytes) / gib
		mem.Status, mem.Detail = grade(gb, 7.5, 5.5), fmt.Sprintf("%.1f GB (8 GB recommended, 6 GB minimum)", gb)
	}
	out = append([]Check{platform}, append(out, cpu, mem)...)

	// Docker's data root is on the Docker host (Docker Desktop's VM on a Mac).
	disk := Check{ID: "disk", Label: "Free space for images and app data"}
	if dfLine, err := host.Shell(ctx, s.docker, w, `df -Pk `+host.Quote(root)+` 2>/dev/null | tail -1`); err != nil {
		disk.Status, disk.Detail = Fail, "can't run the host helper: "+err.Error()
	} else if _, free, ok := parseDF(dfLine); ok {
		gb := float64(free) / gib
		disk.Status, disk.Detail = grade(gb, 20, 10), fmt.Sprintf("%.0f GB free on the disk holding %s", gb, root)
	} else {
		disk.Status, disk.Detail = Warn, "couldn't read disk usage"
	}

	// Published ports bind on the machine itself (the Mac with Docker Desktop).
	ports := Check{ID: "ports", Label: "Stack ports free"}
	script, parse := `cat /proc/net/tcp /proc/net/tcp6 2>/dev/null`, listening
	if s.mac() {
		script, parse = `lsof -nP -iTCP -sTCP:LISTEN 2>/dev/null; true`, lsofListening
	}
	if raw, err := s.machine.Shell(ctx, w, script); err != nil {
		ports.Status, ports.Detail = Skip, "couldn't list listening ports: "+err.Error()
	} else {
		ports = s.portsCheck(ctx, w, ports, parse(raw))
	}
	return append(out, disk, ports, s.clockCheck(ctx))
}

func (s *Service) platformCheck(dockerOS string) Check {
	c := Check{ID: "platform", Label: "Platform", Status: OK}
	switch {
	case s.mac():
		c.Detail = "macOS with " + dockerOS + ". Good for trying dockarr out; run it on a Linux VM for the real stack."
	case dockerOS == "Docker Desktop":
		c.Status = Warn
		c.Detail = "dockarr is running inside Docker Desktop, so host checks see its VM, not your computer. On a Mac, run dockarr natively instead (see the development docs)."
	default:
		c.Detail = "Linux · " + dockerOS
	}
	return c
}

// grade is OK at or above good, Warn at or above min, else Fail.
func grade(v, good, min float64) string {
	switch {
	case v >= good:
		return OK
	case v >= min:
		return Warn
	}
	return Fail
}

var leadingInt = regexp.MustCompile(`^v?(\d+)`)

func (s *Service) versionCheck(ctx context.Context, w io.Writer, id, label string, major int, args ...string) Check {
	c := Check{ID: id, Label: label}
	v, err := s.docker.Run(ctx, w, args...)
	v = strings.TrimSpace(v)
	m := leadingInt.FindStringSubmatch(v)
	switch {
	case err != nil:
		c.Status, c.Detail = Fail, err.Error()
	case m == nil:
		c.Status, c.Detail = Warn, "unrecognised version "+v
	default:
		n, _ := strconv.Atoi(m[1])
		c.Status, c.Detail = OK, v
		if n < major {
			c.Status, c.Detail = Fail, fmt.Sprintf("%s (version %d or newer needed)", v, major)
		}
	}
	return c
}

// parseDF reads a `df -Pk` data line into total and available bytes.
func parseDF(line string) (total, avail int64, ok bool) {
	f := strings.Fields(strings.TrimSpace(line))
	if len(f) < 6 {
		return 0, 0, false
	}
	t, err1 := strconv.ParseInt(f[1], 10, 64)
	a, err2 := strconv.ParseInt(f[3], 10, 64)
	return t * 1024, a * 1024, err1 == nil && err2 == nil
}

// listening returns the TCP ports in LISTEN state from /proc/net/tcp{,6}.
func listening(procNet string) map[int]bool {
	out := map[int]bool{}
	sc := bufio.NewScanner(strings.NewReader(procNet))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 4 || f[3] != "0A" {
			continue
		}
		if _, hexPort, ok := strings.Cut(f[1], ":"); ok {
			if p, err := strconv.ParseInt(hexPort, 16, 32); err == nil {
				out[int(p)] = true
			}
		}
	}
	return out
}

var publishedPort = regexp.MustCompile(`:(\d+)->`)

// portsCheck finds stack host ports that something other than the stack is
// already listening on.
func (s *Service) portsCheck(ctx context.Context, w io.Writer, c Check, inUse map[int]bool) Check {
	f, err := s.stack.Desired(ctx)
	if err != nil {
		c.Status, c.Detail = Fail, err.Error()
		return c
	}
	ours := map[int]bool{}
	ps, _ := s.docker.Run(ctx, w, "ps", "--filter", "label=com.docker.compose.project="+stack.Project, "--format", "{{.Ports}}")
	for _, m := range publishedPort.FindAllStringSubmatch(ps, -1) {
		p, _ := strconv.Atoi(m[1])
		ours[p] = true
	}
	var clashes []string
	for id, svc := range f.Services {
		for _, p := range svc.Ports {
			hostPort, _, _ := strings.Cut(p, ":")
			n, _ := strconv.Atoi(hostPort)
			if strings.HasSuffix(p, "/tcp") && inUse[n] && !ours[n] {
				clashes = append(clashes, fmt.Sprintf("%d (%s)", n, id))
			}
		}
	}
	slices.Sort(clashes)
	if len(clashes) > 0 {
		c.Status, c.Detail = Fail, "already in use on the host: "+strings.Join(clashes, ", ")+". Stop what uses them or change the host port in Stack."
		return c
	}
	c.Status, c.Detail = OK, "every enabled service's host port is available"
	return c
}

// publicIP asks TraceURL (Cloudflare's trace format: "ip=…" and "ts=<unix
// seconds with fraction>" lines) for this machine's public IP, and returns how
// far the local clock is from Cloudflare's.
func (s *Service) publicIP(ctx context.Context) (ip string, skew time.Duration, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.TraceURL, nil)
	if err != nil {
		return "", 0, err
	}
	start := time.Now()
	res, err := s.http.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("public IP lookup: %w", err)
	}
	defer res.Body.Close()
	mid := start.Add(time.Since(start) / 2)
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("public IP lookup: %s", res.Status)
	}
	for _, l := range strings.Split(string(b), "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
		switch k {
		case "ip":
			ip = v
		case "ts":
			if ts, err := strconv.ParseFloat(v, 64); err == nil {
				skew = mid.Sub(time.Unix(0, int64(ts*1e9)))
			}
		}
	}
	if ip == "" {
		return "", 0, errors.New("public IP lookup: unexpected answer")
	}
	return ip, skew, nil
}

func (s *Service) clockCheck(ctx context.Context) Check {
	c := Check{ID: "clock", Label: "Clock"}
	s.publicIP(ctx) // warm up, so the measured request skips DNS and TLS setup
	_, skew, err := s.publicIP(ctx)
	if err != nil {
		c.Status, c.Detail = Warn, "couldn't compare with internet time: "+err.Error()
		return c
	}
	skew = skew.Abs().Round(100 * time.Millisecond)
	c.Status = grade(-skew.Seconds(), -2, -30)
	c.Detail = fmt.Sprintf("within %s of internet time", skew)
	if c.Status != OK {
		c.Detail = fmt.Sprintf("off by %s; enable NTP (timedatectl set-ntp true). VPN and TLS need an accurate clock", skew)
	}
	return c
}
