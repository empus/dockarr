package setup

import (
	"context"
	"fmt"
	"io"
	"time"
)

// backUpNow is the Backups step's action: everything, now.
func (s *Service) backUpNow(ctx context.Context, w io.Writer, _ *env, _ Input) error {
	return s.backupAll(ctx, w, nil)
}

// checkBackups reports the schedule, the latest backup and the copy on the
// share. It only reads.
func (s *Service) checkBackups(_ context.Context, _ io.Writer, e *env) []Check {
	schedule := Check{ID: "schedule", Label: "Daily backup"}
	if e.global("backup_daily") == "true" {
		schedule.Status, schedule.Detail = OK, fmt.Sprintf("at %d:00, keeping %d of each", e.globalInt("backup_hour"), e.globalInt("backup_keep"))
	} else {
		schedule.Status, schedule.Detail = Warn, "off: nothing is backed up unless you back up now"
	}
	latest := Check{ID: "latest", Label: "Latest backup"}
	list, err := s.Backups()
	switch {
	case err != nil:
		latest.Status, latest.Detail = Fail, err.Error()
	case len(list) == 0:
		latest.Status, latest.Detail, latest.Fix = Warn, "none yet", "run"
	default:
		apps := map[string]bool{}
		for _, b := range list {
			if b.Time.Equal(list[0].Time) {
				apps[b.App] = true
			}
		}
		latest.Status = OK
		latest.Detail = fmt.Sprintf("%s ago, of %d app%s", time.Since(list[0].Time).Round(time.Minute), len(apps), plural(len(apps)))
		if time.Since(list[0].Time) > 48*time.Hour && e.global("backup_daily") == "true" {
			latest.Status, latest.Detail = Warn, latest.Detail+"; the daily backup hasn't run for 2 days"
		}
	}
	share := Check{ID: "share", Label: "A copy on the share", Status: Skip, Detail: "off"}
	if e.global("backup_share") == "true" {
		share.Status, share.Detail = OK, "in "+e.global("data_dir")+"/"+e.global("backup_share_dir")+", created if missing"
		if e.global("backup_encrypt") == "true" {
			share.Detail += "; encrypted with your passphrase"
			if err := passphraseOK(e.global("backup_passphrase")); err != nil {
				share.Status, share.Detail = Fail, err.Error()
			}
		}
	}
	return []Check{schedule, latest, share}
}
