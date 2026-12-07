// Package docker wraps the Docker Engine API for listing, inspecting,
// streaming logs from and sampling stats of containers.
package docker

import (
	"context"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"
)

// Client talks to the local Docker daemon (DOCKER_HOST or the default socket).
type Client struct{ api *client.Client }

// Container is the API view of a container.
type Container struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Image   string   `json:"image"`
	State   string   `json:"state" enum:"created,running,paused,restarting,removing,exited,dead"`
	Status  string   `json:"status" doc:"Human-readable status, e.g. 'Up 3 hours'"`
	Health  string   `json:"health,omitempty" doc:"healthy, unhealthy or starting when a healthcheck exists"`
	Created int64    `json:"created" doc:"Unix seconds"`
	Ports   []string `json:"ports"`
	Project string   `json:"project,omitempty" doc:"Compose project label"`
	Service string   `json:"service,omitempty" doc:"Compose service label"`
}

// Mount is a volume or bind mount on a container.
type Mount struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	ReadWrite   bool   `json:"readWrite"`
}

// ContainerDetail adds inspect-only fields to Container.
type ContainerDetail struct {
	Container
	StartedAt     string   `json:"startedAt"`
	RestartPolicy string   `json:"restartPolicy"`
	Networks      []string `json:"networks"`
	Mounts        []Mount  `json:"mounts"`
}

// New creates a client configured from the environment.
func New() (*Client, error) {
	c, err := client.New(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}
	return &Client{api: c}, nil
}

// Close releases the client.
func (c *Client) Close() error { return c.api.Close() }

// List returns all containers, running or not, sorted by name.
func (c *Client) List(ctx context.Context) ([]Container, error) {
	res, err := c.api.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	out := make([]Container, 0, len(res.Items))
	for _, s := range res.Items {
		ct := Container{
			ID:      s.ID,
			Image:   s.Image,
			State:   string(s.State),
			Status:  s.Status,
			Created: s.Created,
			Project: s.Labels["com.docker.compose.project"],
			Service: s.Labels["com.docker.compose.service"],
			Ports:   []string{},
		}
		if len(s.Names) > 0 {
			ct.Name = strings.TrimPrefix(s.Names[0], "/")
		}
		if s.Health != nil {
			ct.Health = string(s.Health.Status)
		}
		// Docker lists a port once per address family (0.0.0.0 and ::).
		for _, p := range s.Ports {
			port := fmt.Sprintf("%d:%d/%s", p.PublicPort, p.PrivatePort, p.Type)
			if p.PublicPort != 0 && !slices.Contains(ct.Ports, port) {
				ct.Ports = append(ct.Ports, port)
			}
		}
		out = append(out, ct)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Inspect returns details for one container by ID or name.
func (c *Client) Inspect(ctx context.Context, id string) (ContainerDetail, error) {
	res, err := c.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return ContainerDetail{}, fmt.Errorf("inspect %s: %w", id, err)
	}
	r := res.Container
	d := ContainerDetail{
		Container: Container{
			ID:    r.ID,
			Name:  strings.TrimPrefix(r.Name, "/"),
			Ports: []string{},
		},
		Networks: []string{},
		Mounts:   []Mount{},
	}
	if r.Config != nil {
		d.Image = r.Config.Image
		d.Project = r.Config.Labels["com.docker.compose.project"]
		d.Service = r.Config.Labels["com.docker.compose.service"]
	}
	if r.State != nil {
		d.State = string(r.State.Status)
		d.StartedAt = r.State.StartedAt
		if r.State.Health != nil {
			d.Health = string(r.State.Health.Status)
		}
	}
	if r.HostConfig != nil {
		d.RestartPolicy = string(r.HostConfig.RestartPolicy.Name)
	}
	if r.NetworkSettings != nil {
		for name := range r.NetworkSettings.Networks {
			d.Networks = append(d.Networks, name)
		}
		sort.Strings(d.Networks)
	}
	for _, m := range r.Mounts {
		d.Mounts = append(d.Mounts, Mount{Source: m.Source, Destination: m.Destination, ReadWrite: m.RW})
	}
	return d, nil
}

// Logs streams a container's combined stdout/stderr as plain text lines,
// each prefixed with an RFC 3339 timestamp. Close the reader to stop.
func (c *Client) Logs(ctx context.Context, id string, tail int, follow bool) (io.ReadCloser, error) {
	ins, err := c.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("inspect %s: %w", id, err)
	}
	rc, err := c.api.ContainerLogs(ctx, id, client.ContainerLogsOptions{
		ShowStdout: true, ShowStderr: true, Timestamps: true, Follow: follow, Tail: fmt.Sprint(tail),
	})
	if err != nil {
		return nil, fmt.Errorf("logs %s: %w", id, err)
	}
	if ins.Container.Config != nil && ins.Container.Config.Tty {
		return rc, nil // TTY output is not multiplexed
	}
	pr, pw := io.Pipe()
	go func() {
		_, err := stdcopy.StdCopy(pw, pw, rc)
		rc.Close()
		pw.CloseWithError(err)
	}()
	return pr, nil
}

// Host is the machine the containers run on, as Docker sees it: on Linux
// the server itself, on a Mac Docker Desktop's VM.
type Host struct {
	Name     string `json:"name" doc:"Its operating system, e.g. Docker Desktop or Ubuntu 24.04"`
	Cores    int    `json:"cores"`
	MemTotal uint64 `json:"memTotal"`
}

// Host reports the Docker host's cores and memory.
func (c *Client) Host(ctx context.Context) (Host, error) {
	res, err := c.api.Info(ctx, client.InfoOptions{})
	if err != nil {
		return Host{}, fmt.Errorf("docker info: %w", err)
	}
	return Host{Name: res.Info.OperatingSystem, Cores: res.Info.NCPU, MemTotal: uint64(max(0, res.Info.MemTotal))}, nil
}
