package media

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/empus/dockarr/internal/plex"
)

var kinds = map[string]bool{"movie": true, "show": true, "season": true, "episode": true, "artist": true,
	"album": true, "track": true, "photo": true}

// fromPlex reads the item Plex names by key. An episode's or season's
// show gives the summary, genres, cast and IDs.
func (l *lookup) fromPlex(ctx context.Context, key string) error {
	m, err := l.pms.Metadata(ctx, key)
	if errors.Is(err, plex.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("Plex: %w", err)
	}
	l.d.Kind = "other"
	if kinds[m.Type] {
		l.d.Kind = m.Type
	}
	top := m
	switch m.Type {
	case "episode", "season":
		l.show = true
		parent := cmp.Or(m.GrandparentRatingKey, m.ParentRatingKey)
		if m.Type == "season" {
			parent = m.ParentRatingKey
		}
		if show, err := l.pms.Metadata(ctx, parent); err == nil {
			top = show
		} else {
			l.fail("Plex", err)
		}
	case "show":
		l.show = true
	}
	switch m.Type {
	case "episode":
		l.d.Title = cmp.Or(top.Title, m.GrandparentTitle)
		l.d.Subtitle = fmt.Sprintf("S%02dE%02d · %s", m.ParentIndex, m.Index, m.Title)
		l.season, l.episode = m.ParentIndex, m.Index
		l.d.Episode = &EpisodeInfo{Season: m.ParentIndex, Number: m.Index, Title: m.Title, Aired: m.Aired,
			Summary: m.Summary, HasFile: len(m.Media) > 0, File: plexFile(m)}
	case "season":
		l.d.Title, l.d.Subtitle = cmp.Or(top.Title, m.ParentTitle), m.Title
	case "album":
		l.d.Title, l.d.Subtitle = m.Title, m.ParentTitle
	case "track":
		l.d.Title, l.d.Subtitle = m.Title, strings.Trim(m.GrandparentTitle+" · "+m.ParentTitle, " ·")
	default:
		l.d.Title = m.Title
	}
	if m.Type == "movie" || m.Type == "episode" || m.Type == "track" {
		l.d.Minutes = int(m.Duration / 60_000)
	}
	l.d.Poster = posterURL(cmp.Or(top.Thumb, m.ParentThumb, m.GrandparentThumb))
	l.applyPlex(top)
	l.d.Plex = &PlexInfo{Key: m.RatingKey, Library: m.Library, Added: m.AddedAt, Watchers: []Watcher{}}
	if m.Type == "movie" || m.Type == "track" {
		l.d.Plex.File = plexFile(m)
	}
	if m.Type == "show" || m.Type == "season" {
		l.d.Plex.Episodes, l.d.Plex.Watched = m.LeafCount, m.ViewedLeafCount
	}
	l.plexLink(ctx, m.RatingKey)
	return nil
}

// applyPlex fills what's still unknown from a film's or show's metadata.
func (l *lookup) applyPlex(m plex.Metadata) {
	d := &l.d
	d.Year = cmp.Or(d.Year, m.Year)
	d.Summary = cmp.Or(d.Summary, m.Summary)
	d.Tagline = cmp.Or(d.Tagline, m.Tagline)
	d.Rated = cmp.Or(d.Rated, m.ContentRating)
	d.Studio = cmp.Or(d.Studio, m.Studio)
	if len(d.Genres) == 0 {
		d.Genres = firstN(m.Genres, 5)
	}
	if len(d.Directors) == 0 {
		d.Directors = firstN(m.Directors, 3)
	}
	if len(d.Cast) == 0 {
		d.Cast = firstN(m.Roles, 6)
	}
	l.plexRating(m.RatingImage, m.Rating, false)
	l.plexRating(m.AudienceRatingImage, m.AudienceRating, true)
	for k, v := range m.IDs() {
		if l.ids[k] == "" {
			l.ids[k] = v
		}
	}
}

// plexRating adds a score Plex shows, named by its image, e.g.
// rottentomatoes://image.rating.ripe.
func (l *lookup) plexRating(image string, v float64, audience bool) {
	scheme, _, _ := strings.Cut(image, "://")
	switch scheme {
	case "imdb":
		l.addRating("IMDb", v, false)
	case "themoviedb":
		l.addRating("TMDB", v, false)
	case "rottentomatoes":
		if audience {
			l.addRating("RT audience", v*10, true)
		} else {
			l.addRating("Rotten Tomatoes", v*10, true)
		}
	}
}

// plexLink links to the item in Plex's web app, which needs the server's ID.
func (l *lookup) plexLink(ctx context.Context, key string) {
	l.s.mu.Lock()
	id := l.s.machine
	l.s.mu.Unlock()
	if id == "" {
		ident, err := l.pms.Identity(ctx)
		if err != nil {
			l.fail("Plex", err)
			return
		}
		id = ident.MachineIdentifier
		l.s.mu.Lock()
		l.s.machine = id
		l.s.mu.Unlock()
	}
	l.link("plex", l.pms.WebURL(id, key))
}

// findInPlex looks for a film or show Sonarr or Radarr named: a title search,
// confirmed by a shared TVDB, TMDB or IMDb ID. For an episode it then finds
// the episode.
func (l *lookup) findInPlex(ctx context.Context) {
	if l.pms == nil || l.d.Title == "" {
		return
	}
	want := "movie"
	if l.show {
		want = "show"
	}
	found, err := l.pms.Search(ctx, l.d.Title)
	if err != nil {
		l.fail("Plex", err)
		return
	}
	tried := 0
	for _, c := range found {
		if c.Type != want || (l.d.Year > 0 && c.Year > 0 && abs(c.Year-l.d.Year) > 1) {
			continue
		}
		if tried++; tried > 5 {
			return
		}
		m, err := l.pms.Metadata(ctx, c.RatingKey)
		if err != nil {
			l.fail("Plex", err)
			return
		}
		if !l.sameIDs(m.IDs()) {
			continue
		}
		l.applyPlex(m)
		l.d.Plex = &PlexInfo{Key: m.RatingKey, Library: m.Library, Added: m.AddedAt, Watchers: []Watcher{}}
		if m.Type == "movie" {
			l.d.Plex.File = plexFile(m)
		} else {
			l.d.Plex.Episodes, l.d.Plex.Watched = m.LeafCount, m.ViewedLeafCount
		}
		key := m.RatingKey
		if ep, ok := l.plexEpisode(ctx, m.RatingKey); ok {
			key = ep.RatingKey
			l.d.Plex.Key, l.d.Plex.Added, l.d.Plex.Episodes, l.d.Plex.Watched = ep.RatingKey, ep.AddedAt, 0, 0
			if f := plexFile(ep); f != nil && l.d.Episode != nil {
				l.d.Episode.File = mergeFile(f, l.d.Episode.File)
			}
		}
		l.plexLink(ctx, key)
		return
	}
}

// plexEpisode finds the episode Sonarr named in a show in Plex.
func (l *lookup) plexEpisode(ctx context.Context, show string) (plex.Metadata, bool) {
	if l.season == 0 && l.episode == 0 {
		return plex.Metadata{}, false
	}
	seasons, err := l.pms.Children(ctx, show)
	if err != nil {
		return plex.Metadata{}, false
	}
	for _, s := range seasons {
		if s.Index != l.season {
			continue
		}
		eps, err := l.pms.Children(ctx, s.RatingKey)
		if err != nil {
			return plex.Metadata{}, false
		}
		for _, e := range eps {
			if e.Index == l.episode {
				return e, true
			}
		}
	}
	return plex.Metadata{}, false
}

// sameIDs reports whether the item shares an ID with what's known.
func (l *lookup) sameIDs(ids map[string]string) bool {
	for _, k := range []string{"tvdb", "tmdb", "imdb"} {
		if ids[k] != "" && ids[k] == l.ids[k] {
			return true
		}
	}
	return false
}

// plexFile describes an item's first file.
func plexFile(m plex.Metadata) *File {
	if len(m.Media) == 0 {
		return nil
	}
	md := m.Media[0]
	f := &File{Resolution: resolution(md.VideoResolution), Video: strings.ToUpper(md.VideoCodec),
		Audio: strings.TrimSpace(strings.ToUpper(md.AudioCodec) + " " + channels(md.AudioChannels)), Bitrate: md.Bitrate}
	for _, p := range md.Parts {
		f.Size += p.Size
	}
	return f
}

// mergeFile adds Sonarr's or Radarr's view of a file (from) to Plex's (f).
func mergeFile(f, from *File) *File {
	if from == nil {
		return f
	}
	if f == nil {
		return from
	}
	out := *f
	out.Quality, out.Group, out.Size = from.Quality, from.Group, cmp.Or(f.Size, from.Size)
	return &out
}

func resolution(r string) string {
	switch strings.ToLower(r) {
	case "":
		return ""
	case "4k", "sd":
		return strings.ToUpper(r)
	}
	return r + "p"
}

func channels(n int) string {
	switch {
	case n == 1:
		return "mono"
	case n == 2:
		return "stereo"
	case n > 2:
		return fmt.Sprintf("%d.1", n-1)
	}
	return ""
}

// posterURL is where the browser gets a Plex image through dockarr.
func posterURL(thumb string) string {
	if thumb == "" {
		return ""
	}
	return "/api/media/poster?plex=" + url.QueryEscape(thumb)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
