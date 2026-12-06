// Package host runs commands on the Docker host and in containers through the
// docker CLI. dockarr itself runs in a container, so host work (mounting the
// NAS, editing /etc/fstab, checking disks and ports) happens in short-lived
// helper containers: a privileged one that enters the host's namespaces, or an
// unprivileged one running as the stack's user to test what the apps will see.
package host

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
)

// HelperImage is the small image used for helper containers. Pinned like
// every other image dockarr runs.
const HelperImage = "alpine:3.23.2"

// Docker runs the docker CLI and returns its standard output. Standard error
// is copied to w, and its last line is included in the error on failure.
type Docker interface {
	Run(ctx context.Context, w io.Writer, args ...string) (string, error)
}

// CLI is the real docker CLI on PATH.
type CLI struct{}

// Run implements Docker.
func (CLI) Run(ctx context.Context, w io.Writer, args ...string) (string, error) {
	return run(exec.CommandContext(ctx, "docker", args...), w)
}

// run returns a command's standard output, copying standard error to w and
// adding its last line to the error on failure.
func run(cmd *exec.Cmd, w io.Writer) (string, error) {
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = io.MultiWriter(&errb, orDiscard(w))
	if err := cmd.Run(); err != nil {
		if last := lastLine(errb.String()); last != "" {
			return out.String(), fmt.Errorf("%s: %w", last, err)
		}
		return out.String(), err
	}
	return out.String(), nil
}

// Machine runs scripts on the computer whose folders, mounts and ports the
// stack uses: the Linux Docker host, or the Mac when dockarr runs natively
// next to Docker Desktop.
type Machine interface {
	Shell(ctx context.Context, w io.Writer, script string) (string, error)
	OS() string // "linux" or "darwin"
}

// DockerHost is the Linux machine running Docker, reached through a
// privileged helper container (see Shell). Used when dockarr runs in a container.
type DockerHost struct{ Docker Docker }

// Shell implements Machine.
func (h DockerHost) Shell(ctx context.Context, w io.Writer, script string) (string, error) {
	return Shell(ctx, h.Docker, w, script)
}

// OS implements Machine.
func (DockerHost) OS() string { return "linux" }

// Local is the computer dockarr itself runs on, used when dockarr runs
// natively (macOS with Docker Desktop). Scripts run as dockarr's own user.
type Local struct{}

// Shell implements Machine.
func (Local) Shell(ctx context.Context, w io.Writer, script string) (string, error) {
	return run(exec.CommandContext(ctx, "/bin/sh", "-c", script), w)
}

// OS implements Machine.
func (Local) OS() string { return runtime.GOOS }

// Shell runs a script as root in the host's mount, UTS, IPC and network
// namespaces, so it sees and changes the real host: its files, mounts and
// listening ports. Only call it with trusted scripts; quote values with Quote.
func Shell(ctx context.Context, d Docker, w io.Writer, script string) (string, error) {
	return d.Run(ctx, w, "run", "--rm", "--privileged", "--pid=host", "--net=host", "--label", "io.dockarr.helper=host",
		HelperImage, "nsenter", "-t", "1", "-m", "-u", "-i", "-n", "--", "sh", "-c", script)
}

// As runs a script in an unprivileged helper container as user ("uid:gid")
// with the given bind mounts ("host:container"), the way stack apps see them.
func As(ctx context.Context, d Docker, w io.Writer, user string, binds []string, script string) (string, error) {
	args := []string{"run", "--rm", "--user", user, "--label", "io.dockarr.helper=test"}
	for _, b := range binds {
		args = append(args, "--volume", b)
	}
	return d.Run(ctx, w, append(args, HelperImage, "sh", "-c", script)...)
}

// Exec runs a command inside a running container.
func Exec(ctx context.Context, d Docker, w io.Writer, container string, cmd ...string) (string, error) {
	return d.Run(ctx, w, append([]string{"exec", container}, cmd...)...)
}

// Quote makes s a single shell word.
func Quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func orDiscard(w io.Writer) io.Writer {
	if w == nil {
		return io.Discard
	}
	return w
}
