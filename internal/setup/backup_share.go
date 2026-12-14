package setup

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/store"
)

// copyToShare copies new backups (as "<app>/<file>") into the backup folder
// on the data share, as the stack user, and keeps the newest backup_keep of
// each app's there. With backup_encrypt, the copies are age-encrypted
// (<file>.age) with the backup passphrase. Missing folders are created; files other than
// dockarr's backups are never touched.
// shareCopyLimit stops a copy to a share that stopped answering, so the
// backup ends and says so instead of holding the setup lock for good.
const shareCopyLimit = 2 * time.Hour

func (s *Service) copyToShare(ctx context.Context, w io.Writer, e *env, files []string) error {
	rel := strings.Trim(e.global("backup_share_dir"), "/")
	if e.global("backup_share") != "true" || rel == "" || len(files) == 0 {
		return nil
	}
	if e.global("backup_encrypt") == "true" {
		fmt.Fprintln(w, "Encrypting the copies")
		enc, cleanup, err := encryptBackups(s.stack.Paths().Backups, files, e.global("backup_passphrase"))
		defer cleanup()
		if err != nil {
			return err
		}
		files = enc
	}
	fmt.Fprintf(w, "Copying to %s on the share\n", rel)
	ctx, cancel := context.WithTimeout(ctx, shareCopyLimit)
	defer cancel()
	src := "/b"
	if s.mac() {
		src = s.stack.Paths().Backups
	} else if err := s.stackCanRead(e, files); err != nil {
		return err
	}
	script := `umask 077
rel=` + host.Quote(rel) + `
cur=.
old=$IFS; IFS=/; set -f
for part in $rel; do
  if [ -d "$cur/$part" ]; then m=$part
  else m=$(ls -1A "$cur" 2>/dev/null | grep -ixF -- "$part" | head -1); fi
  if [ -z "$m" ]; then mkdir "$cur/$part" || exit 1; m=$part; echo "Created ${cur#./}/$part" >&2; fi
  cur="$cur/$m"
done
IFS=$old; set +f
for f in ` + quoted(files) + `; do
  app=${f%%/*}
  [ -d "$cur/$app" ] || mkdir "$cur/$app" || exit 1
  cp ` + host.Quote(src) + `/"$f" "$cur/$app/.part" && mv "$cur/$app/.part" "$cur/$f" || exit 1
  ls -1 "$cur/$app" | grep -E "^$app-[0-9]{8}-[0-9]{6}\.(tar\.gz|db)(\.age)?$" | sort -r | tail -n +` + strconv.Itoa(max(e.globalInt("backup_keep"), 1)+1) + ` | while read -r old; do rm "$cur/$app/$old"; done
done`
	if s.mac() {
		_, err := s.machine.Shell(ctx, w, "cd "+host.Quote(e.global("data_dir"))+" || exit 1\n"+script)
		return err
	}
	_, err := host.As(ctx, s.docker, w, "test", e.user, []string{e.global("data_dir") + ":/data", s.stack.Paths().HostBackups + ":/b:ro"}, "cd /data || exit 1\n"+script)
	return err
}

// stackCanRead lets the stack user, who makes the share copy on Linux, read
// the new backups: dockarr's backup folders get the stack's group (PGID)
// with mode 0750 and the files 0640. That's no wider than the app data
// folders the backups come from, which the stack user owns.
func (s *Service) stackCanRead(e *env, files []string) error {
	gid, err := strconv.Atoi(e.global("pgid"))
	if err != nil {
		return fmt.Errorf("the stack's group ID %q isn't a number", e.global("pgid"))
	}
	set := func(p string, mode os.FileMode) error {
		if err := os.Chown(p, -1, gid); err != nil {
			return fmt.Errorf("let the stack user read the backups: %w", err)
		}
		return os.Chmod(p, mode)
	}
	root := s.stack.Paths().Backups
	if err := set(root, 0o750); err != nil {
		return err
	}
	for _, f := range files {
		if err := set(filepath.Join(root, filepath.Dir(f)), 0o750); err != nil {
			return err
		}
		if err := set(filepath.Join(root, f), 0o640); err != nil {
			return err
		}
	}
	return nil
}

// backupLastKey records when the scheduled backup last ran, so it runs once
// a day even across restarts.
const backupLastKey = "backup.last"

// RunBackups backs everything up once a day, at backup_hour, until ctx
// ends. A failure is sent as a notification.
func (s *Service) RunBackups(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s.scheduledBackup(ctx, time.Now())
	}
}

func (s *Service) scheduledBackup(ctx context.Context, now time.Time) {
	e, err := s.env(ctx)
	if err != nil || e.global("backup_daily") != "true" || e.globalInt("backup_hour") != now.Hour() {
		return
	}
	today := now.Format(time.DateOnly)
	rows, _ := s.store.Settings(ctx)
	for _, r := range rows {
		if r.Key == backupLastKey && r.Value == today {
			return
		}
	}
	release, err := s.reserve("backups", "backup")
	if err != nil {
		return // a setup task is running: try again next minute
	}
	defer release()
	_ = s.store.SaveSettings(ctx, []store.Setting{{Key: backupLastKey, Value: today}}, nil)
	if err := s.backupAll(ctx, io.Discard, nil); err != nil {
		slog.Warn("backup", "err", err)
		_ = s.Notify(ctx, notify.Message{Kind: notify.Problem, Topic: notify.TopicBackups, Title: "Backups", Text: "Tonight's backup didn't fully work: " + err.Error()})
	}
}
