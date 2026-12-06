package stack

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
)

// CLI runs the docker compose CLI (bundled in dockarr's image) against the
// stack project in dir.
type CLI struct{ Dir string }

func (c CLI) Run(ctx context.Context, w io.Writer, args ...string) error {
	fmt.Fprintf(w, "$ docker compose %s\n", strings.Join(args, " "))
	full := append([]string{
		"compose", "--ansi", "never", "--progress", "plain",
		"--project-name", Project, "--project-directory", c.Dir, "--file", filepath.Join(c.Dir, "compose.yaml"),
	}, args...)
	cmd := exec.CommandContext(ctx, "docker", full...)
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker compose %s: %w", args[0], err)
	}
	return nil
}

// ComposeVersion reports the docker compose version, or an error if the CLI
// or its compose plugin is missing.
func ComposeVersion(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", "compose", "version", "--short").Output()
	if err != nil {
		return "", fmt.Errorf("docker compose not available: %w", err)
	}
	return string(bytes.TrimSpace(out)), nil
}
