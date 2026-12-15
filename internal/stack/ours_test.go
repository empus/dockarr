package stack

import (
	"testing"

	"github.com/empus/dockarr/internal/docker"
)

func TestOurs(t *testing.T) {
	for _, tc := range []struct {
		c    docker.Container
		want bool
	}{
		{docker.Container{Name: "sonarr", Project: Project}, true},
		{docker.Container{Name: "dockarr", Project: SelfProject}, true},
		{docker.Container{Name: "dockarr"}, true},
		{docker.Container{Name: "plex", Project: "plex", Image: "plexinc/pms-docker:latest"}, true},
		{docker.Container{Name: "plex", Image: "lscr.io/linuxserver/plex:1.41"}, true},
		{docker.Container{Name: "gitlab", Project: "gitlab", Image: "gitlab/gitlab-ee:latest"}, false},
		{docker.Container{Name: "bench-mongo", Image: "mongo:7.0"}, false},
		{docker.Container{Name: "plexporter", Image: "example/plexporter:1"}, false},
	} {
		if got := Ours(tc.c); got != tc.want {
			t.Errorf("Ours(%s, %s) = %v, want %v", tc.c.Name, tc.c.Image, got, tc.want)
		}
	}
}
