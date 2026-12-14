package setup

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/version"
)

// SelfImage is where dockarr's releases are published, one tag per release.
const SelfImage = "ghcr.io/empus/dockarr"

var releaseTag = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// Self is this dockarr, for updating itself. main sets it.
type Self struct {
	Version   string // e.g. v0.2.0; "dev" or a git describe isn't a release
	Image     string // DOCKARR_IMAGE: the image it runs
	DeployDir string // DOCKARR_DEPLOY_DIR: the host folder with compose.yaml and .env
	Log       string // update.log, as dockarr sees it
	HostLog   string // the same file on the host
}

// SelfUpdate is a newer release of dockarr.
type SelfUpdate struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Auto    bool   `json:"auto" doc:"dockarr can update itself; otherwise how says what to do"`
	How     string `json:"how,omitempty"`
}

// selfUpdateHow says why dockarr can't update itself here, or "" if it can.
func (s *Service) selfUpdateHow() string {
	const rerun = "run the installer again (curl -fsSL https://raw.githubusercontent.com/empus/dockarr/main/install.sh | bash)"
	switch {
	case s.mac():
		return "On a Mac, " + rerun + "."
	case !strings.HasPrefix(s.Self.Image, SelfImage+":"):
		return "This dockarr was built from source: " + rerun + "."
	case s.Self.DeployDir == "":
		return "To let dockarr update itself, " + rerun + " once."
	}
	return ""
}

// checkSelf looks for a newer release of dockarr. A build that isn't a
// release (dev, or a branch) has nothing to compare.
func (s *Service) checkSelf(ctx context.Context) *SelfUpdate {
	if !releaseTag.MatchString(s.Self.Version) {
		return nil
	}
	tags, err := s.registry.Tags(ctx, SelfImage)
	if err != nil {
		slog.Info("check for a newer dockarr", "err", err) // e.g. the package isn't public yet
		return nil
	}
	var releases []string
	for _, t := range tags {
		if releaseTag.MatchString(t) {
			releases = append(releases, t)
		}
	}
	latest := version.Latest(s.Self.Version, releases)
	if latest == "" {
		return nil
	}
	how := s.selfUpdateHow()
	return &SelfUpdate{Current: s.Self.Version, Latest: latest, Auto: how == "", How: how}
}

// PrepareSelfUpdate reserves updating dockarr to the release the last check
// found. A helper container on the host pulls the image, writes it to
// deploy/.env and recreates dockarr's container; the stack keeps running.
// The helper outlives dockarr's restart and logs to update.log.
func (s *Service) PrepareSelfUpdate(tag string) (func(context.Context, io.Writer) error, error) {
	s.upd.mu.Lock()
	su := s.upd.self
	s.upd.mu.Unlock()
	switch {
	case su == nil || su.Latest != tag:
		return nil, &InputError{"that isn't the newer dockarr the last check found: check again"}
	case !su.Auto:
		return nil, &InputError{su.How}
	}
	release, err := s.reserve("updates", "dockarr")
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, w io.Writer) error {
		defer release()
		fmt.Fprintf(w, "Updating dockarr from %s to %s\n", su.Current, tag)
		_, err := s.docker.Run(ctx, w, "run", "-d", "--rm", "--privileged", "--pid=host", "--net=host",
			"--label", "io.dockarr.helper=self-update", host.HelperImage,
			"nsenter", "-t", "1", "-m", "-u", "-i", "-n", "--", "sh", "-c", selfUpdateScript(s.Self, SelfImage+":"+tag))
		if err != nil {
			return fmt.Errorf("start the update: %w", err)
		}
		fmt.Fprintln(w, "dockarr downloads the new version and restarts in a minute or two; your apps keep running. This page reconnects by itself, and Updates shows how it went.")
		return nil
	}, nil
}

// selfUpdateScript pulls image, then points deploy/.env at it and recreates
// dockarr. A failed pull changes nothing. If the new version isn't running
// steadily (30 seconds without a restart) within 3 minutes, it puts the old
// image back in .env and recreates dockarr on it. .env is rewritten in
// place, so it keeps its owner.
func selfUpdateScript(self Self, image string) string {
	return `sleep 2
cd ` + host.Quote(self.DeployDir) + ` || exit 1
log=` + host.Quote(self.HostLog) + `
old=$(grep '^DOCKARR_IMAGE=' .env 2>/dev/null | head -1 | cut -d= -f2-)
use() {
  env=$(grep -v '^DOCKARR_IMAGE=' .env 2>/dev/null; [ -z "$1" ] || echo "DOCKARR_IMAGE=$1") &&
  printf '%s\n' "$env" > .env &&
  docker compose -f compose.yaml up -d --no-build dockarr
}
steady() {
  i=0; up=0
  while [ $i -lt 36 ]; do
    if [ "$(docker inspect -f '{{.State.Status}} {{.RestartCount}}' dockarr 2>/dev/null)" = "running 0" ]; then
      up=$((up + 1)); [ $up -ge 6 ] && return 0
    else
      up=0
    fi
    i=$((i + 1)); sleep 5
  done
  return 1
}
{
  echo "$(date): updating dockarr to ` + image + `"
  if ! docker pull ` + host.Quote(image) + `; then
    echo "$(date): the download failed; dockarr is still on the version it had"
  elif use ` + host.Quote(image) + ` && steady; then
    echo "$(date): done"
  else
    echo "$(date): the new version didn't keep running, so dockarr is going back to ${old:-the version it had}"
    if use "$old" && steady; then
      echo "$(date): back on ${old:-the version it had}; the update failed"
    else
      echo "$(date): dockarr didn't start on the old version either: run docker compose -f $(pwd)/compose.yaml up -d, and see docker logs dockarr"
    fi
  fi
} >>"$log" 2>&1`
}

// selfLog is the end of the last self-update's log, if it was in the last
// week.
func (s *Service) selfLog() []string {
	info, err := os.Stat(s.Self.Log)
	if err != nil || time.Since(info.ModTime()) > 7*24*time.Hour {
		return nil
	}
	raw, err := os.ReadFile(s.Self.Log)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	for i := len(lines) - 1; i >= 0; i-- { // from the last attempt on
		if strings.Contains(lines[i], ": updating dockarr to ") {
			lines = lines[i:]
			break
		}
	}
	return lines[max(0, len(lines)-12):]
}
