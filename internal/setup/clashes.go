package setup

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/stack"
)

// A stack service can't start when something outside the stack already
// uses what it needs on this machine: a host port. These find those clashes
// for the Host step's checks and before every apply, so they're explained
// instead of failing inside docker compose.

// portClash is a host port of a stack service that something other than the
// stack already listens on. Key is the service's port setting, empty when
// the port can't be moved (a service on the host's network); Free is a port
// nothing uses, to move it to.
type portClash struct {
	ID, Key    string
	Port, Free int
}

// listeningPorts lists the TCP ports something listens on, on this machine
// (the Mac with Docker Desktop).
func (s *Service) listeningPorts(ctx context.Context, w io.Writer) (map[int]bool, error) {
	script, parse := `cat /proc/net/tcp /proc/net/tcp6 2>/dev/null`, listening
	if s.mac() {
		script, parse = `lsof -nP -iTCP -sTCP:LISTEN 2>/dev/null; true`, lsofListening
	}
	raw, err := s.machine.Shell(ctx, w, script)
	if err != nil {
		return nil, err
	}
	return parse(raw), nil
}

// portClashes finds the TCP host ports of the enabled services in ids (all
// of them when ids is nil) that something other than the stack listens on.
func (s *Service) portClashes(ctx context.Context, w io.Writer, ids []string) ([]portClash, error) {
	cfg, err := s.stack.Config(ctx)
	if err != nil {
		return nil, err
	}
	inUse, err := s.listeningPorts(ctx, w)
	if err != nil {
		return nil, err
	}
	ours := map[int]bool{} // published by the stack's own containers
	ps, _ := s.docker.Run(ctx, w, "ps", "--filter", "label=com.docker.compose.project="+stack.Project, "--format", "{{.Ports}}")
	for _, m := range publishedPort.FindAllStringSubmatch(ps, -1) {
		p, _ := strconv.Atoi(m[1])
		ours[p] = true
	}
	taken := map[int]bool{} // every enabled service's host ports
	var mine []portClash
	for _, mf := range s.stack.Catalog().Services {
		sc := cfg.Services[mf.ID]
		if sc == nil || !sc.Enabled {
			continue
		}
		for _, p := range mf.Ports {
			if cmp.Or(p.Protocol, "tcp") != "tcp" {
				continue
			}
			c := portClash{ID: mf.ID, Key: catalog.PortKey(p)}
			c.Port, _ = strconv.Atoi(sc.Values[c.Key])
			if mf.HostNetwork {
				c.Port, c.Key = p.Container, ""
			}
			taken[c.Port] = true
			if ids == nil || slices.Contains(ids, mf.ID) {
				mine = append(mine, c)
			}
		}
	}
	var out []portClash
	for _, c := range mine {
		if !inUse[c.Port] || ours[c.Port] {
			continue
		}
		if c.Key != "" {
			c.Free = freePort(c.Port, inUse, taken)
			taken[c.Free] = true
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b portClash) int { return cmp.Compare(a.Port, b.Port) })
	return out, nil
}

// freePort is the first port above from that's in neither set, or 0.
func freePort(from int, a, b map[int]bool) int {
	for n := from + 1; n < 65536; n++ {
		if !a[n] && !b[n] {
			return n
		}
	}
	return 0
}

// describe says which port clashes, whose it is, and where it can go.
func (s *Service) describe(c portClash) string {
	switch {
	case c.Key == "":
		return fmt.Sprintf("%d (%s, which uses this machine's own network)", c.Port, s.AppName(c.ID))
	case c.Free == 0:
		return fmt.Sprintf("%d (%s)", c.Port, s.AppName(c.ID))
	}
	return fmt.Sprintf("%d (%s; %d is free)", c.Port, s.AppName(c.ID), c.Free)
}

func (s *Service) describeAll(cs []portClash) string {
	var parts []string
	for _, c := range cs {
		parts = append(parts, s.describe(c))
	}
	return strings.Join(parts, ", ")
}

// portsCheck finds stack host ports that something other than the stack is
// already listening on, offering to move them to free ones.
func (s *Service) portsCheck(ctx context.Context, w io.Writer) Check {
	c := Check{ID: "ports", Label: "Stack ports free"}
	clashes, err := s.portClashes(ctx, w, nil)
	switch {
	case err != nil:
		c.Status, c.Detail = Skip, "couldn't list listening ports: "+err.Error()
	case len(clashes) > 0:
		c.Status, c.Detail = Fail, "already in use on this machine: "+s.describeAll(clashes)+
			". Stop what uses them, or move the stack's to free ports: Use free ports does it, or set them in Stack."
		if slices.ContainsFunc(clashes, func(c portClash) bool { return c.Free > 0 }) {
			c.Fix = "freeports"
		}
	default:
		c.Status, c.Detail = OK, "every enabled service's host port is available"
	}
	return c
}

// freePorts moves every stack port that something else uses to the free one
// suggested. Running apps pick it up when the stack is next applied.
func (s *Service) freePorts(ctx context.Context, w io.Writer, _ *env, _ Input) error {
	clashes, err := s.portClashes(ctx, w, nil)
	if err != nil {
		return fmt.Errorf("list listening ports: %w", err)
	}
	moved := 0
	for _, c := range clashes {
		if c.Free == 0 {
			fmt.Fprintf(w, "%s: port %d can't be moved; stop what uses it\n", s.AppName(c.ID), c.Port)
			continue
		}
		if err := s.stack.UpdateService(ctx, c.ID, nil, map[string]string{c.Key: strconv.Itoa(c.Free)}); err != nil {
			return err
		}
		fmt.Fprintf(w, "%s: port %d → %d\n", s.AppName(c.ID), c.Port, c.Free)
		moved++
	}
	if moved > 0 {
		fmt.Fprintln(w, "Saved. Apps already running move to their new port when the stack is next applied.")
	}
	return nil
}

// clashError explains clashes that stop the services in ids from starting.
func (s *Service) clashError(ctx context.Context, ids []string) error {
	ports, err := s.portClashes(ctx, nil, ids)
	if err != nil || len(ports) == 0 {
		return nil // can't tell: let docker compose try
	}
	return fmt.Errorf("something on this machine already uses port %s. Stop it, or move the stack's port: Settings → Host → Use free ports, or the app's ports in Stack", s.describeAll(ports))
}
