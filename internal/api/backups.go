package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/setup"
)

type backupsOutput struct {
	Body struct {
		Backups []setup.Backup `json:"backups" doc:"On this server, newest first"`
	}
}

func (s *Server) registerBackups() {
	tags := []string{"backups"}
	huma.Register(s.api, huma.Operation{
		OperationID: "list-backups", Method: http.MethodGet, Path: "/api/backups", Tags: tags,
		Summary: "List the backups of the apps' data and dockarr's database on this server", Security: secured,
	}, func(ctx context.Context, _ *struct{}) (*backupsOutput, error) {
		out := &backupsOutput{}
		var err error
		out.Body.Backups, err = s.Setup.Backups()
		return out, err
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "run-backup", Method: http.MethodPost, Path: "/api/backups/run", Tags: tags,
		Summary:     "Back up now: dockarr's database and every app's data, or only some apps",
		Description: "Each app is stopped while its folder is read, then started again. Backups are copied to the share when that's on.",
		Security:    secured, DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
	}, func(ctx context.Context, in *struct {
		Body *struct {
			Apps []string `json:"apps,omitempty" maxItems:"64" doc:"Only these apps (service IDs); none backs up everything"`
		}
	}) (*taskOutput, error) {
		var apps []string
		if in.Body != nil {
			apps = in.Body.Apps
		}
		run, err := s.Setup.PrepareBackup(apps)
		if err != nil {
			return nil, setupErr(err)
		}
		out := s.startTask("Back up", run)
		s.Setup.SetTaskID(out.Body.TaskID)
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "restore-backup", Method: http.MethodPost, Path: "/api/backups/restore", Tags: tags,
		Summary:     "Put an app's data back from one of its backups",
		Description: "The app's current data is backed up first. It's stopped while its folder is replaced, and what backups leave out (caches, logs, Plex's artwork) is kept.",
		Security:    secured, DefaultStatus: http.StatusAccepted, Errors: []int{409, 422},
	}, func(ctx context.Context, in *struct {
		Body struct {
			App  string `json:"app" pattern:"^[a-z][a-z0-9_]*$" maxLength:"64"`
			File string `json:"file" maxLength:"128"`
		}
	}) (*taskOutput, error) {
		run, err := s.Setup.PrepareRestore(in.Body.App, in.Body.File)
		if err != nil {
			return nil, setupErr(err)
		}
		out := s.startTask("Restore "+in.Body.App, run)
		s.Setup.SetTaskID(out.Body.TaskID)
		return out, nil
	})
}
