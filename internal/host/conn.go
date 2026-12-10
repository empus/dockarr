package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strings"
	"sync"
	"syscall"
)

// ConnDocker is a Docker that can also run a command in a container and
// talk to it as a connection.
type ConnDocker interface {
	ExecConn(ctx context.Context, container string, cmd ...string) (net.Conn, error)
}

// ExecConn implements ConnDocker: the command's standard input and output,
// e.g. nc reaching a port inside a container that isn't published. ctx only
// bounds starting it; closing the connection ends the command. When the
// command fails, reads return what it said on standard error.
func (CLI) ExecConn(ctx context.Context, container string, cmd ...string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c := exec.Command("docker", append([]string{"exec", "-i", container}, cmd...)...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	ec := &execConn{}
	c.Stderr = &ec.stderr
	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("docker exec: %w", err)
	}
	inner, outer := net.Pipe()
	ec.Conn = outer
	ec.stop = sync.OnceFunc(func() {
		syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
		inner.Close()
	})
	go func() {
		io.Copy(inner, stdout)
		c.Wait()
		ec.stop()
	}()
	go func() {
		io.Copy(stdin, inner)
		stdin.Close()
		ec.stop()
	}()
	return ec, nil
}

// execConn is a command's standard input and output as a connection.
type execConn struct {
	net.Conn
	stop   func()
	stderr lockedBuffer
}

func (e *execConn) Read(p []byte) (int, error) {
	n, err := e.Conn.Read(p)
	if err != nil && (errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe)) {
		if msg := lastLine(e.stderr.String()); msg != "" {
			return n, errors.New(msg)
		}
	}
	return n, err
}

func (e *execConn) Close() error {
	err := e.Conn.Close()
	e.stop()
	return err
}

// lockedBuffer is a bytes.Buffer safe to write from the command and read here.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.TrimSpace(l.b.String())
}
