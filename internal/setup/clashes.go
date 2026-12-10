package setup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/stack"
)

// A stack service can't start when something outside the stack already
// uses what it needs on this machine: a host port, or its container's name.
// These find those clashes for the Host step's checks and before every
// apply, so they're explained instead of failing inside docker compose.
// dockarr never changes the other program or container; it can move the
// stack's port or rename the stack's container.

// portClash is a host port of a stack service that something other than the
// stack already uses. Key is the service's port setting, empty when the port
// can't be moved (a service on the host's network); Free is a port nothing
// uses, to move it to.
type portClash struct {
	ID, Key    string
	Port, Free int
	protos     []string
}

// udpMark separates the TCP and UDP parts of the port listing.
const udpMark = "=== udp"

// listeningPorts lists the ports something listens on, on this machine (the
// Mac with Docker Desktop), as "6881/tcp" and "6881/udp".
func (s *Service) listeningPorts(ctx context.Context, w io.Writer) (map[string]bool, error) {
	script := `cat /proc/net/tcp /proc/net/tcp6 2>/dev/null; echo '` + udpMark + `'; cat /proc/net/udp /proc/net/udp6 2>/dev/null`
	tcp, udp := func(s string) map[int]bool { return listening(s, "0A") }, func(s string) map[int]bool { return listening(s, "07") }
	if s.mac() {
		script = `lsof -nP -iTCP -sTCP:LISTEN 2>/dev/null; echo '` + udpMark + `'; lsof -nP -iUDP 2>/dev/null; true`
		tcp, udp = lsofListening, lsofUDP
	}
	raw, err := s.machine.Shell(ctx, w, script)
	if err != nil {
		return nil, err
	}
	t, u, _ := strings.Cut(raw, udpMark)
	out := map[string]bool{}
	for proto, ports := range map[string]map[int]bool{"tcp": tcp(t), "udp": udp(u)} {
		for p := range ports {
			out[fmt.Sprintf("%d/%s", p, proto)] = true
		}
	}
	return out, nil
}

// portClashes finds the host ports of the enabled services in ids (all of
// them when ids is nil) that something other than the stack uses.
func (s *Service) portClashes(ctx context.Context, w io.Writer, ids []string) ([]portClash, error) {
	cfg, err := s.stack.Config(ctx)
	if err != nil {
		return nil, err
	}
	inUse, err := s.listeningPorts(ctx, w)
	if err != nil {
		return nil, err
	}
	ours := map[string]bool{}    // published by the stack's running containers
	running := map[string]bool{} // the stack's running services
	ps, _ := s.docker.Run(ctx, w, "ps", "--filter", "label=com.docker.compose.project="+stack.Project,
		"--format", `{{.Label "com.docker.compose.service"}}`+"\t{{.Ports}}")
	for _, line := range strings.Split(ps, "\n") {
		id, ports, _ := strings.Cut(line, "\t")
		running[id] = true
		for _, m := range publishedPort.FindAllStringSubmatch(ports, -1) {
			ours[m[1]+"/"+m[2]] = true
		}
	}
	taken := map[int]bool{} // every enabled service's host ports
	var mine []portClash
	for _, mf := range s.stack.Catalog().Services {
		sc := cfg.Services[mf.ID]
		if sc == nil || !sc.Enabled {
			continue
		}
		for _, p := range mf.Ports {
			if p.WithoutVPN && stack.Routed(&mf, cfg) || mf.HostNetwork && running[mf.ID] {
				continue // not published, or the stack's own app on the host's network listens there
			}
			c := portClash{ID: mf.ID, Key: catalog.PortKey(p), protos: p.Protocols()}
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
	used := func(port int, protos []string) bool {
		return slices.ContainsFunc(protos, func(proto string) bool {
			k := fmt.Sprintf("%d/%s", port, proto)
			return inUse[k] && !ours[k]
		})
	}
	var out []portClash
	for _, c := range mine {
		if !used(c.Port, c.protos) {
			continue
		}
		if c.Key != "" {
			for n := c.Port + 1; n < 65536 && c.Free == 0; n++ {
				if !taken[n] && !slices.ContainsFunc(c.protos, func(proto string) bool { return inUse[fmt.Sprintf("%d/%s", n, proto)] }) {
					c.Free = n
				}
			}
			taken[c.Free] = true
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b portClash) int { return cmp.Compare(a.Port, b.Port) })
	return out, nil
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

// otherContainer is a container on this machine that isn't the stack's.
type otherContainer struct{ Name, Project, Image, State string }

func (c otherContainer) String() string {
	from := "not from a compose project"
	if c.Project != "" {
		from = "from compose project " + c.Project
	}
	return fmt.Sprintf("%s (%s, image %s, %s)", c.Name, from, c.Image, c.State)
}

// otherContainers lists the containers, running or not, that aren't in the
// stack's compose project.
func (s *Service) otherContainers(ctx context.Context, w io.Writer) ([]otherContainer, error) {
	out, err := s.docker.Run(ctx, w, "ps", "--all", "--format",
		`{{.Names}}	{{.Label "com.docker.compose.project"}}	{{.Image}}	{{.State}}`)
	if err != nil {
		return nil, err
	}
	var list []otherContainer
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Split(line, "\t")
		if len(f) == 4 && f[0] != "" && f[1] != stack.Project {
			list = append(list, otherContainer{f[0], f[1], f[2], f[3]})
		}
	}
	return list, nil
}

// nameClash is a stack service whose container name another container
// already has; Free is a name nothing uses, to rename the stack's to.
type nameClash struct {
	ID, Free string
	Other    otherContainer
}

// nameClashes finds the enabled services in ids (all when nil) whose
// container name a container outside the stack already has.
func (s *Service) nameClashes(ctx context.Context, w io.Writer, ids []string) ([]nameClash, error) {
	cfg, err := s.stack.Config(ctx)
	if err != nil {
		return nil, err
	}
	others, err := s.otherContainers(ctx, w)
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, o := range others {
		taken[o.Name] = true
	}
	for _, mf := range s.stack.Catalog().Services {
		taken[stack.ContainerNameOf(&mf, cfg)] = true
	}
	var out []nameClash
	for _, mf := range s.stack.Catalog().Services {
		sc := cfg.Services[mf.ID]
		if sc == nil || !sc.Enabled || ids != nil && !slices.Contains(ids, mf.ID) {
			continue
		}
		name := stack.ContainerNameOf(&mf, cfg)
		i := slices.IndexFunc(others, func(o otherContainer) bool { return o.Name == name })
		if i < 0 {
			continue
		}
		free := "dockarr-" + mf.ID
		for n := 2; taken[free]; n++ {
			free = fmt.Sprintf("dockarr-%s-%d", mf.ID, n)
		}
		taken[free] = true
		out = append(out, nameClash{ID: mf.ID, Free: free, Other: others[i]})
	}
	return out, nil
}

func (s *Service) describeNames(cs []nameClash) string {
	var parts []string
	for _, c := range cs {
		parts = append(parts, fmt.Sprintf("%s's name is taken by %s; %s is free", s.AppName(c.ID), c.Other, c.Free))
	}
	return strings.Join(parts, "; ")
}

// namesCheck finds stack container names that other containers have.
func (s *Service) namesCheck(ctx context.Context, w io.Writer) Check {
	c := Check{ID: "names", Label: "Container names free"}
	clashes, err := s.nameClashes(ctx, w, nil)
	switch {
	case err != nil:
		c.Status, c.Detail = Skip, "couldn't list the containers: "+err.Error()
	case len(clashes) > 0:
		c.Status, c.Fix = Fail, "rename"
		c.Detail = s.describeNames(clashes) + ". dockarr never touches the other container: remove it yourself, or rename the stack's (Rename ours does it, or set Container name in Stack)."
	default:
		c.Status, c.Detail = OK, "no other container has a stack app's name"
	}
	return c
}

// renameContainers gives each stack container whose name another container
// has the free name suggested. Deployed apps get it when next applied.
func (s *Service) renameContainers(ctx context.Context, w io.Writer, _ *env, _ Input) error {
	clashes, err := s.nameClashes(ctx, w, nil)
	if err != nil {
		return fmt.Errorf("list the containers: %w", err)
	}
	for _, c := range clashes {
		if err := s.stack.UpdateService(ctx, c.ID, nil, map[string]string{catalog.ContainerNameKey: c.Free}); err != nil {
			return err
		}
		fmt.Fprintf(w, "%s's container will be %s (%s keeps its name)\n", s.AppName(c.ID), c.Free, c.Other.Name)
	}
	return nil
}

// clashError explains clashes that stop the services in ids from starting.
// When it can't tell, it lets docker compose try.
func (s *Service) clashError(ctx context.Context, ids []string) error {
	var errs []error
	if names, err := s.nameClashes(ctx, nil, ids); err == nil && len(names) > 0 {
		errs = append(errs, fmt.Errorf("%s. dockarr never touches the other container: remove it, or rename the stack's with Settings → Host → Rename ours, or Container name in Stack", s.describeNames(names)))
	}
	if ports, err := s.portClashes(ctx, nil, ids); err == nil && len(ports) > 0 {
		errs = append(errs, fmt.Errorf("something on this machine already uses port %s. Stop it, or move the stack's port: Settings → Host → Use free ports, or the app's ports in Stack", s.describeAll(ports)))
	}
	return errors.Join(errs...)
}
