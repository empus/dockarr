package wiring

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// The quality profile: Recyclarr adds the one its "quality" setting picks
// to Sonarr and Radarr (see its manifest), Seerr requests with it, and the
// library can be moved to it.

// qualityProfiles are the profiles' names in Sonarr and Radarr, by
// Recyclarr's quality setting.
var qualityProfiles = map[string]map[string]string{
	"compact": {"sonarr": "Compact 1080p", "radarr": "Compact 1080p"},
	"trash":   {"sonarr": "WEB-1080p", "radarr": "HD Bluray + WEB"},
}

// profileName is the quality profile dockarr uses in Sonarr or Radarr, or
// "" while Recyclarr, which adds it, is off.
func (r *run) profileName(id string) string {
	if !r.enabled("recyclarr") {
		return ""
	}
	return qualityProfiles[r.cfg.Services["recyclarr"].Values["quality"]][id]
}

// syncRecyclarr runs Recyclarr's sync, so the quality profile and sizes
// reach Sonarr and Radarr now instead of at midnight, e.g. after the
// setting changed. A sync that changes nothing takes a second or two.
func (r *run) syncRecyclarr(ctx context.Context, out io.Writer) error {
	fmt.Fprintf(out, "  syncing %s and its sizes to Sonarr and Radarr\n", cmp.Or(r.profileName("radarr"), r.profileName("sonarr")))
	if _, err := r.Docker.Run(ctx, nil, "exec", "recyclarr", "recyclarr", "sync"); err != nil {
		return fmt.Errorf("sync: %w (its log has the details)", err)
	}
	return nil
}

// arrProfile is a Sonarr or Radarr quality profile.
type arrProfile struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// library is what Sonarr has of its shows, or Radarr of its movies, and
// the quality profile each uses.
type library struct {
	a        api
	id       string
	kind     string      // "shows" or "movies"
	items    map[int]int // show or movie ID → profile ID
	profiles []arrProfile
}

func (r *run) library(ctx context.Context, id string) (*library, error) {
	a, err := r.client(id)
	if err != nil {
		return nil, err
	}
	l := &library{a: a, id: id, kind: "movies", items: map[int]int{}}
	path := "/movie"
	if id == "sonarr" {
		l.kind, path = "shows", "/series"
	}
	var items []struct {
		ID        int `json:"id"`
		ProfileID int `json:"qualityProfileId"`
	}
	if err := a.get(ctx, path, &items); err != nil {
		return nil, err
	}
	for _, it := range items {
		l.items[it.ID] = it.ProfileID
	}
	return l, a.get(ctx, "/qualityprofile", &l.profiles)
}

// profile returns the ID of the profile named name, or -1.
func (l *library) profile(name string) int {
	if i := slices.IndexFunc(l.profiles, func(p arrProfile) bool { return p.Name == name }); i >= 0 {
		return l.profiles[i].ID
	}
	return -1
}

// others counts the items not on profile want, by their profile's name.
func (l *library) others(want int) (n int, by map[string]int) {
	by = map[string]int{}
	for _, pid := range l.items {
		if pid == want {
			continue
		}
		name := fmt.Sprintf("profile %d", pid)
		if i := slices.IndexFunc(l.profiles, func(p arrProfile) bool { return p.ID == pid }); i >= 0 {
			name = l.profiles[i].Name
		}
		by[name]++
		n++
	}
	return n, by
}

// summary is e.g. "Any 73, HD-1080p 2".
func summary(by map[string]int) string {
	names := slices.Sorted(maps.Keys(by))
	slices.SortStableFunc(names, func(a, b string) int { return by[b] - by[a] })
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = fmt.Sprintf("%s %d", n, by[n])
	}
	return strings.Join(parts, ", ")
}

// moveAction is the Settings → Apps action that moves an app's library to the
// quality profile.
func moveAction(id string) string {
	if id == "sonarr" {
		return "moveshows"
	}
	return "movemovies"
}

// checkQuality reports whether Sonarr or Radarr has the quality profile and
// how much of its library uses it.
func (r *run) checkQuality(ctx context.Context, id string) Finding {
	want := r.profileName(id)
	f := Finding{ID: id + ".quality", Label: r.name(id) + "'s quality profile", Status: Warn}
	l, err := r.library(ctx, id)
	if err != nil {
		f.Detail = err.Error()
		return f
	}
	pid := l.profile(want)
	if pid < 0 {
		f.Detail, f.Fix = fmt.Sprintf("%s isn't in %s yet. Deploy and connect has Recyclarr add it.", want, r.name(id)), "deploy"
		return f
	}
	n, by := l.others(pid)
	switch {
	case len(l.items) == 0:
		f.Status, f.Detail = OK, fmt.Sprintf("no %s yet; new ones use %s", l.kind, want)
	case n == 0:
		f.Status, f.Detail = OK, fmt.Sprintf("all %d %s use %s", len(l.items), l.kind, want)
	default:
		f.Detail = fmt.Sprintf("%d of %d %s use other profiles (%s). New ones use %s; move the others to it too.",
			n, len(l.items), l.kind, summary(by), want)
		f.Fix = moveAction(id)
	}
	return f
}

// MoveLibrary moves every show in Sonarr, or movie in Radarr, to the
// quality profile. Files stay as they are: the app replaces those below
// the profile's cutoff when it finds a better release.
func (w *Wirer) MoveLibrary(ctx context.Context, out io.Writer, id string) error {
	r, err := w.start(ctx, nil)
	if err != nil {
		return err
	}
	want := r.profileName(id)
	if want == "" {
		return fmt.Errorf("turn on Recyclarr first: it adds the quality profile")
	}
	l, err := r.library(ctx, id)
	if err != nil {
		return fmt.Errorf("%s: %w", r.name(id), err)
	}
	pid := l.profile(want)
	if pid < 0 {
		return fmt.Errorf("%s isn't in %s yet; run Deploy and connect first", want, r.name(id))
	}
	n, by := l.others(pid)
	if n == 0 {
		fmt.Fprintf(out, "All %d %s already use %s\n", len(l.items), l.kind, want)
		return nil
	}
	var ids []int
	for item, p := range l.items {
		if p != pid {
			ids = append(ids, item)
		}
	}
	slices.Sort(ids)
	fmt.Fprintf(out, "Moving %d %s to %s (from %s)\n", n, l.kind, want, summary(by))
	path, key := "/movie/editor", "movieIds"
	if id == "sonarr" {
		path, key = "/series/editor", "seriesIds"
	}
	if err := l.a.send(ctx, http.MethodPut, path, map[string]any{key: ids, "qualityProfileId": pid}); err != nil {
		return fmt.Errorf("%s: %w", r.name(id), err)
	}
	fmt.Fprintf(out, "Done. Files stay as they are; %s replaces those below the profile's cutoff (CAMs, 720p, blocked formats) "+
		"when it finds a better release. Wanted → Cutoff Unmet in %s lists them.\n", r.name(id), r.name(id))
	return nil
}
