// Package host runs commands on the Docker host and in containers through the
// docker CLI. dockarr itself runs in a container, so host work (mounting the
// NAS, editing /etc/fstab, checking disks and ports) happens in short-lived
// helper containers: a privileged one that enters the host's namespaces, or an
// unprivileged one running as the stack's user to test what the apps will see.
package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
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

// InputDocker is a Docker that can also give a command standard input.
type InputDocker interface {
	RunInput(ctx context.Context, w io.Writer, stdin string, args ...string) (string, error)
}

// RunInput implements InputDocker.
func (CLI) RunInput(ctx context.Context, w io.Writer, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdin = strings.NewReader(stdin)
	return run(cmd, w)
}

// waitDelay is how long a command's output is waited for once it ends or is
// cancelled. A child stuck in a hung NFS mount can't be killed and would
// otherwise hold its output open, and dockarr with it, until the NAS answers.
const waitDelay = 5 * time.Second

// running are the process groups of the commands running now, to kill on
// shutdown.
var running = struct {
	sync.Mutex
	pgids map[int]bool
}{pgids: map[int]bool{}}

// run returns a command's standard output, copying standard error to w and
// adding its last line to the error on failure. The command runs in its own
// process group, and the whole group is killed when ctx ends or dockarr
// stops (see Stop), so a script's children don't outlive it.
func run(cmd *exec.Cmd, w io.Writer) (string, error) {
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = io.MultiWriter(&errb, orDiscard(w))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = waitDelay
	if err := cmd.Start(); err != nil {
		return "", err
	}
	pgid := cmd.Process.Pid
	running.Lock()
	running.pgids[pgid] = true
	running.Unlock()
	err := cmd.Wait()
	running.Lock()
	delete(running.pgids, pgid)
	running.Unlock()
	if err != nil {
		if last := lastLine(errb.String()); last != "" {
			return out.String(), fmt.Errorf("%s: %w", last, err)
		}
		return out.String(), err
	}
	return out.String(), nil
}

// Stop kills every command dockarr started that's still running, and its
// children. Call it when dockarr shuts down.
func Stop() {
	running.Lock()
	defer running.Unlock()
	for pgid := range running.pgids {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	}
}

// Machine runs scripts on the computer whose folders, mounts and ports the
// stack uses: the Linux Docker host, or the Mac when dockarr runs natively
// next to Docker Desktop.
type Machine interface {
	Shell(ctx context.Context, w io.Writer, script string) (string, error)
	// ShellInput is Shell with stdin as the script's standard input, for
	// secrets, which must never be in a command line.
	ShellInput(ctx context.Context, w io.Writer, stdin, script string) (string, error)
	OS() string // "linux" or "darwin"
}

// DockerHost is the Linux machine running Docker, reached through a
// privileged helper container (see Shell). Used when dockarr runs in a container.
type DockerHost struct{ Docker Docker }

// Shell implements Machine.
func (h DockerHost) Shell(ctx context.Context, w io.Writer, script string) (string, error) {
	return Shell(ctx, h.Docker, w, script)
}

// ShellInput implements Machine.
func (h DockerHost) ShellInput(ctx context.Context, w io.Writer, stdin, script string) (string, error) {
	d, ok := h.Docker.(InputDocker)
	if !ok {
		return "", errors.New("internal error: this docker client can't give a command input")
	}
	return d.RunInput(ctx, w, stdin, append([]string{"run", "-i"}, shellArgs(script)[1:]...)...)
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

// ShellInput implements Machine.
func (Local) ShellInput(ctx context.Context, w io.Writer, stdin, script string) (string, error) {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", script)
	cmd.Stdin = strings.NewReader(stdin)
	return run(cmd, w)
}

// OS implements Machine.
func (Local) OS() string { return runtime.GOOS }

// Shell runs a script as root in the host's mount, UTS, IPC and network
// namespaces, so it sees and changes the real host: its files, mounts and
// listening ports. Only call it with trusted scripts; quote values with Quote.
func Shell(ctx context.Context, d Docker, w io.Writer, script string) (string, error) {
	return d.Run(ctx, w, shellArgs(script)...)
}

func shellArgs(script string) []string {
	return []string{"run", "--rm", "--privileged", "--pid=host", "--net=host", "--label", "io.dockarr.helper=host",
		HelperImage, "nsenter", "-t", "1", "-m", "-u", "-i", "-n", "--", "sh", "-c", script}
}

// As runs a script in an unprivileged helper container as user ("uid:gid")
// with the given bind mounts ("host:container"), the way stack apps see them.
// The container is labelled io.dockarr.helper=<kind>.
func As(ctx context.Context, d Docker, w io.Writer, kind, user string, binds []string, script string) (string, error) {
	args := []string{"run", "--rm", "--user", user, "--label", "io.dockarr.helper=" + kind}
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
