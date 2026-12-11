package setup

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/stack"
	"github.com/empus/dockarr/internal/version"
)

// Every update downloads a new image and leaves the old one on the system
// disk. dockarr keeps, for each app, the version it runs, the one its last
// update rolls back to, and a newer one downloaded for an update not yet
// installed; for itself, the version it runs and the release before. Older
// versions of those images are removed. Docker refuses to remove an image a
// container uses, so nothing in use is touched, and images of anything else
// on the machine are left alone.

// image is one image on the Docker host.
type image struct {
	repo, tag, id string
	size          int64
}

func (i image) ref() string {
	if i.tag == "<none>" {
		return i.id
	}
	return i.repo + ":" + i.tag
}

// images lists the Docker host's images, with their sizes.
func (s *Service) images(ctx context.Context) ([]image, error) {
	out, err := s.docker.Run(ctx, nil, "image", "ls", "--no-trunc", "--format", "{{.Repository}}\t{{.Tag}}\t{{.ID}}")
	if err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}
	var list []image
	ids := map[string]bool{}
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		f := strings.Split(line, "\t")
		if len(f) == 3 {
			list = append(list, image{repo: f[0], tag: f[1], id: f[2]})
			ids[f[2]] = true
		}
	}
	if len(ids) == 0 {
		return list, nil
	}
	sizes, err := s.docker.Run(ctx, nil, append([]string{"image", "inspect", "--format", "{{.Id}}\t{{.Size}}"}, slices.Sorted(maps.Keys(ids))...)...)
	if err != nil {
		return list, nil // sizes are only for reporting
	}
	size := map[string]int64{}
	for line := range strings.SplitSeq(strings.TrimSpace(sizes), "\n") {
		if id, n, ok := strings.Cut(line, "\t"); ok {
			size[id], _ = strconv.ParseInt(n, 10, 64)
		}
	}
	for i := range list {
		list[i].size = size[list[i].id]
	}
	return list, nil
}

// keptImages is, per image repository dockarr manages, the tags to keep.
func (s *Service) keptImages(ctx context.Context) (map[string]map[string]bool, error) {
	e, err := s.env(ctx)
	if err != nil {
		return nil, err
	}
	keep := map[string]map[string]bool{}
	add := func(repo, tag string) {
		if keep[repo] == nil {
			keep[repo] = map[string]bool{}
		}
		if tag != "" {
			keep[repo][tag] = true
		}
	}
	arch := s.stack.Paths().Arch
	cat := s.stack.Catalog()
	for i := range cat.Services {
		mf := &cat.Services[i]
		add(mf.Image, stack.TagOf(mf, e.cfg.Services[mf.ID], arch))
	}
	for _, rb := range s.Updates(ctx).Rollbacks {
		if mf, ok := cat.Get(rb.App); ok {
			add(mf.Image, rb.From)
		}
	}
	s.upd.mu.Lock()
	for _, u := range s.upd.updates {
		if mf, ok := cat.Get(u.App); ok {
			add(mf.Image, u.Latest)
		}
	}
	s.upd.mu.Unlock()
	repo, tag, _ := strings.Cut(host.HelperImage, ":")
	add(repo, tag)
	add(SelfImage, s.Self.Version)
	return keep, nil
}

// oldImages are the images PruneImages would remove: other versions of the
// images dockarr manages, and untagged leftovers of them.
func (s *Service) oldImages(ctx context.Context, all []image) ([]image, error) {
	keep, err := s.keptImages(ctx)
	if err != nil {
		return nil, err
	}
	// dockarr's release before the one it runs stays, to go back to.
	prev := ""
	if releaseTag.MatchString(s.Self.Version) {
		for _, i := range all {
			if i.repo == SelfImage && releaseTag.MatchString(i.tag) && version.Newer(s.Self.Version, i.tag) && (prev == "" || version.Newer(i.tag, prev)) {
				prev = i.tag
			}
		}
	}
	var old []image
	for _, i := range all {
		tags, ours := keep[i.repo]
		switch {
		case !ours || tags[i.tag]:
		case i.repo == SelfImage && (i.tag == prev || !releaseTag.MatchString(i.tag) || !releaseTag.MatchString(s.Self.Version) || version.Newer(i.tag, s.Self.Version)):
			// a source build, a newer release, or the one to go back to
		default:
			old = append(old, i)
		}
	}
	return old, nil
}

// PruneImages removes old versions of the images dockarr manages, saying
// what it removed, and returns the bytes freed. An image a container still
// uses is skipped.
func (s *Service) PruneImages(ctx context.Context, w io.Writer) (int64, error) {
	all, err := s.images(ctx)
	if err != nil {
		return 0, err
	}
	old, err := s.oldImages(ctx, all)
	if err != nil {
		return 0, err
	}
	// An old tag of an image that's also kept under another tag frees nothing.
	shared := map[string]bool{}
	for _, i := range all {
		if !slices.Contains(old, i) {
			shared[i.id] = true
		}
	}
	var freed int64
	for _, i := range old {
		if shared[i.id] {
			i.size = 0
		}
		if _, err := s.docker.Run(ctx, nil, "image", "rm", i.ref()); err != nil {
			fmt.Fprintf(w, "  kept %s: %v\n", i.ref(), err)
			continue
		}
		freed += i.size
		fmt.Fprintf(w, "  removed %s (%s)\n", i.ref(), formatBytes(i.size))
	}
	return freed, nil
}

// imageSize is the size of an image on the Docker host, or 0.
func imageSize(all []image, repo, tag string) (int64, bool) {
	for _, i := range all {
		if i.repo == repo && i.tag == tag {
			return i.size, true
		}
	}
	return 0, false
}
