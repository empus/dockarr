package stack

import (
	"strings"

	"github.com/empus/dockarr/internal/docker"
)

// SelfProject is dockarr's own compose project.
const SelfProject = "dockarr"

// Ours reports whether a container belongs with dockarr: dockarr itself,
// the media stack's apps, or a Plex server on this machine, which dockarr
// can use in place of the stack's. Other containers on the machine are none
// of dockarr's business, so it neither lists nor acts on them.
func Ours(c docker.Container) bool {
	return c.Project == Project || c.Project == SelfProject || c.Name == "dockarr" || PlexImage(c.Image)
}

// PlexImage reports whether an image is Plex Media Server.
func PlexImage(image string) bool {
	img := strings.ToLower(image)
	return strings.Contains(img, "pms-docker") || strings.Contains(img, "/plex:") || strings.HasSuffix(img, "/plex")
}
