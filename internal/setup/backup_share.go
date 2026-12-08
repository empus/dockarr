package setup

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/store"
)

// copyToShare copies new backups (as "<app>/<file>") into the backup folder
// on the data share, as the stack user, and keeps the newest backup_keep of
// each app's there. Missing folders are created; files other than
// dockarr's backups are never touched.
func (s *Service) copyToShare(ctx context.Context, w io.Writer, e *env, files []string) error {
	rel := strings.Trim(e.global("backup_share_dir"), "/")
	if e.global("backup_share") != "true" || rel == "" || len(files) == 0 {
		return nil
	}
	fmt.Fprintf(w, "Copying to %s on the share\n", rel)
	src := "/b"
	if s.mac() {
		src = s.stack.Paths().Backups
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
  ls -1 "$cur/$app" | grep -E "^$app-[0-9]{8}-[0-9]{6}\.(tar\.gz|db)$" | sort -r | tail -n +` + strconv.Itoa(max(e.globalInt("backup_keep"), 1)+1) + ` | while read -r old; do rm "$cur/$app/$old"; done
done`
	if s.mac() {
		_, err := s.machine.Shell(ctx, w, "cd "+host.Quote(e.global("data_dir"))+" || exit 1\n"+script)
		return err
	}
	_, err := host.As(ctx, s.docker, w, e.user, []string{e.global("data_dir") + ":/data", s.stack.Paths().HostBackups + ":/b:ro"}, "cd /data || exit 1\n"+script)
	return err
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
		_ = s.Notify(ctx, notify.Message{Kind: notify.Problem, Title: "Backups", Text: "Tonight's backup didn't fully work: " + err.Error()})
	}
}
