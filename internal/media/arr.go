package media

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

type quality struct {
	Quality struct {
		Name string `json:"name"`
	} `json:"quality"`
}

// arrFile is an episode's or film's file in Sonarr or Radarr.
type arrFile struct {
	Size         int64   `json:"size"`
	Quality      quality `json:"quality"`
	ReleaseGroup string  `json:"releaseGroup"`
}

func (f *arrFile) file() *File {
	if f == nil {
		return nil
	}
	return &File{Quality: f.Quality.Quality.Name, Group: f.ReleaseGroup, Size: f.Size}
}

type series struct {
	ID            int      `json:"id"`
	Title         string   `json:"title"`
	Year          int      `json:"year"`
	Overview      string   `json:"overview"`
	Status        string   `json:"status"`
	Network       string   `json:"network"`
	Certification string   `json:"certification"`
	Genres        []string `json:"genres"`
	TitleSlug     string   `json:"titleSlug"`
	TvdbID        int      `json:"tvdbId"`
	TmdbID        int      `json:"tmdbId"`
	ImdbID        string   `json:"imdbId"`
	Monitored     bool     `json:"monitored"`
	Profile       int      `json:"qualityProfileId"`
	NextAiring    string   `json:"nextAiring"`
	Ratings       struct {
		Value float64 `json:"value"`
	} `json:"ratings"`
	Statistics struct {
		SizeOnDisk int64 `json:"sizeOnDisk"`
	} `json:"statistics"`
	Seasons []struct {
		SeasonNumber int  `json:"seasonNumber"`
		Monitored    bool `json:"monitored"`
		Statistics   struct {
			EpisodeFileCount int `json:"episodeFileCount"`
			EpisodeCount     int `json:"episodeCount"`
		} `json:"statistics"`
	} `json:"seasons"`
}

type episode struct {
	ID            int    `json:"id"`
	SeasonNumber  int    `json:"seasonNumber"`
	EpisodeNumber int    `json:"episodeNumber"`
	Title         string `json:"title"`
	AirDateUTC    string `json:"airDateUtc"`
	Overview      string `json:"overview"`
	HasFile       bool   `json:"hasFile"`
	FileID        int    `json:"episodeFileId"`
	Runtime       int    `json:"runtime"`
}

type score struct {
	Value float64 `json:"value"`
}

type movie struct {
	ID              int      `json:"id"`
	Title           string   `json:"title"`
	Year            int      `json:"year"`
	Overview        string   `json:"overview"`
	Status          string   `json:"status"`
	Studio          string   `json:"studio"`
	Certification   string   `json:"certification"`
	Runtime         int      `json:"runtime"`
	Genres          []string `json:"genres"`
	TitleSlug       string   `json:"titleSlug"`
	TmdbID          int      `json:"tmdbId"`
	ImdbID          string   `json:"imdbId"`
	Monitored       bool     `json:"monitored"`
	HasFile         bool     `json:"hasFile"`
	Profile         int      `json:"qualityProfileId"`
	DigitalRelease  string   `json:"digitalRelease"`
	PhysicalRelease string   `json:"physicalRelease"`
	MovieFile       *arrFile `json:"movieFile"`
	Ratings         struct {
		IMDb           score `json:"imdb"`
		TMDB           score `json:"tmdb"`
		Metacritic     score `json:"metacritic"`
		RottenTomatoes score `json:"rottenTomatoes"`
	} `json:"ratings"`
}

// arrGet calls Sonarr's or Radarr's v3 API.
func (s *Service) arrGet(ctx context.Context, app, path string, out any) error {
	a, err := s.Locate(ctx, app)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.Base+"/api/v3"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", a.Key)
	return s.getJSON(req, out)
}

// getJSON sends req and decodes its JSON answer; a 404 is ErrNotFound.
func (s *Service) getJSON(req *http.Request, out any) error {
	res, err := s.HTTP.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // leave out the URL
		}
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	switch {
	case err != nil:
		return err
	case res.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case res.StatusCode == http.StatusUnauthorized:
		return errors.New("it refused dockarr's API key: apply it again on the Stack page")
	case res.StatusCode/100 != 2:
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return json.Unmarshal(raw, out)
}

func appName(app string) string {
	if app == Sonarr {
		return "Sonarr"
	}
	return "Radarr"
}

// fromArrID reads the series (and episode) or film Sonarr or Radarr names.
func (l *lookup) fromArrID(ctx context.Context, ref Ref) error {
	wrap := func(err error) error {
		if errors.Is(err, ErrNotFound) {
			return err
		}
		return fmt.Errorf("%s: %w", appName(ref.App), err)
	}
	if ref.App == Radarr {
		var m movie
		if err := l.s.arrGet(ctx, Radarr, "/movie/"+strconv.Itoa(ref.ID), &m); err != nil {
			return wrap(err)
		}
		l.d.Kind = "movie"
		l.setMovie(m)
		return nil
	}
	var sr series
	if err := l.s.arrGet(ctx, Sonarr, "/series/"+strconv.Itoa(ref.ID), &sr); err != nil {
		return wrap(err)
	}
	l.d.Kind = "show"
	if ref.Episode > 0 {
		var e episode
		if err := l.s.arrGet(ctx, Sonarr, "/episode/"+strconv.Itoa(ref.Episode), &e); err != nil {
			return wrap(err)
		}
		l.d.Kind = "episode"
		l.season, l.episode = e.SeasonNumber, e.EpisodeNumber
		l.d.Subtitle = fmt.Sprintf("S%02dE%02d · %s", e.SeasonNumber, e.EpisodeNumber, e.Title)
		l.d.Minutes = e.Runtime
		l.d.Episode = &EpisodeInfo{Season: e.SeasonNumber, Number: e.EpisodeNumber, Title: e.Title, Aired: e.AirDateUTC,
			Summary: e.Overview, HasFile: e.HasFile}
		l.setEpisode(ctx, e)
	}
	l.setSeries(sr)
	return nil
}

// fromArr finds the item Plex named in Sonarr or Radarr, by its IDs.
func (l *lookup) fromArr(ctx context.Context) {
	if l.d.Kind != "movie" && !l.show {
		return
	}
	if !l.show {
		var found []movie
		path := "/movie" // with no TMDB ID, every film, to match on the IMDb ID
		if l.ids["tmdb"] != "" {
			path += "?tmdbId=" + url.QueryEscape(l.ids["tmdb"])
		}
		if err := l.s.arrGet(ctx, Radarr, path, &found); err != nil {
			l.fail("Radarr", err)
			return
		}
		if i := slices.IndexFunc(found, func(m movie) bool { return l.sameIDs(movieIDs(m)) }); i >= 0 {
			l.setMovie(found[i])
		}
		return
	}
	var found []series
	path := "/series" // with no TVDB ID, every show, to match on the others
	if l.ids["tvdb"] != "" {
		path += "?tvdbId=" + url.QueryEscape(l.ids["tvdb"])
	}
	if err := l.s.arrGet(ctx, Sonarr, path, &found); err != nil {
		l.fail("Sonarr", err)
		return
	}
	i := slices.IndexFunc(found, func(s series) bool { return l.sameIDs(seriesIDs(s)) })
	if i < 0 {
		return
	}
	l.setSeries(found[i])
	if l.d.Episode == nil {
		return
	}
	var eps []episode
	if err := l.s.arrGet(ctx, Sonarr, "/episode?seriesId="+strconv.Itoa(found[i].ID), &eps); err != nil {
		l.fail("Sonarr", err)
		return
	}
	for _, e := range eps {
		if e.SeasonNumber == l.season && e.EpisodeNumber == l.episode {
			l.setEpisode(ctx, e)
		}
	}
}

func movieIDs(m movie) map[string]string {
	return map[string]string{"tmdb": nonzero(m.TmdbID), "imdb": m.ImdbID}
}

func seriesIDs(s series) map[string]string {
	return map[string]string{"tvdb": nonzero(s.TvdbID), "tmdb": nonzero(s.TmdbID), "imdb": s.ImdbID}
}

func nonzero(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// setEpisode adds Sonarr's file for the episode, and remembers it to find
// when it was grabbed.
func (l *lookup) setEpisode(ctx context.Context, e episode) {
	l.episodeID = e.ID
	if l.d.Episode.Aired == "" {
		l.d.Episode.Aired = e.AirDateUTC
	}
	if !e.HasFile || e.FileID == 0 {
		return
	}
	var f arrFile
	if err := l.s.arrGet(ctx, Sonarr, "/episodefile/"+strconv.Itoa(e.FileID), &f); err != nil {
		l.fail("Sonarr", err)
		return
	}
	l.d.Episode.HasFile = true
	l.d.Episode.File = mergeFile(l.d.Episode.File, f.file())
}

// setSeries adds Sonarr's view of a show, filling what's still unknown.
func (l *lookup) setSeries(s series) {
	l.show = true
	d := &l.d
	d.Title = cmp.Or(d.Title, s.Title)
	d.Year = cmp.Or(d.Year, s.Year)
	d.Summary = cmp.Or(d.Summary, s.Overview)
	d.Studio = cmp.Or(d.Studio, s.Network)
	d.Rated = cmp.Or(d.Rated, s.Certification)
	d.Poster = cmp.Or(d.Poster, fmt.Sprintf("/api/media/poster?app=%s&id=%d", Sonarr, s.ID))
	if len(d.Genres) == 0 && len(s.Genres) > 0 {
		d.Genres = s.Genres[:min(len(s.Genres), 5)]
	}
	l.addRating("TVDB", s.Ratings.Value, false)
	for k, v := range seriesIDs(s) {
		l.ids[k] = cmp.Or(l.ids[k], v)
	}
	info := &SeriesInfo{ID: s.ID, Monitored: s.Monitored, Status: s.Status, Size: s.Statistics.SizeOnDisk,
		Next: s.NextAiring, Seasons: []Season{}}
	for _, sn := range s.Seasons {
		if sn.SeasonNumber == 0 && sn.Statistics.EpisodeFileCount == 0 {
			continue // no specials
		}
		info.Seasons = append(info.Seasons, Season{Number: sn.SeasonNumber, Have: sn.Statistics.EpisodeFileCount,
			Total: sn.Statistics.EpisodeCount, Monitored: sn.Monitored})
	}
	slices.SortFunc(info.Seasons, func(a, b Season) int { return a.Number - b.Number })
	d.Series, l.profileID = info, s.Profile
	if s.TitleSlug != "" {
		l.link(Sonarr, "/series/"+url.PathEscape(s.TitleSlug))
	}
}

// setMovie adds Radarr's view of a film, filling what's still unknown.
func (l *lookup) setMovie(m movie) {
	d := &l.d
	d.Title = cmp.Or(d.Title, m.Title)
	d.Year = cmp.Or(d.Year, m.Year)
	d.Summary = cmp.Or(d.Summary, m.Overview)
	d.Studio = cmp.Or(d.Studio, m.Studio)
	d.Rated = cmp.Or(d.Rated, m.Certification)
	d.Minutes = cmp.Or(d.Minutes, m.Runtime)
	d.Poster = cmp.Or(d.Poster, fmt.Sprintf("/api/media/poster?app=%s&id=%d", Radarr, m.ID))
	if len(d.Genres) == 0 && len(m.Genres) > 0 {
		d.Genres = m.Genres[:min(len(m.Genres), 5)]
	}
	l.addRating("IMDb", m.Ratings.IMDb.Value, false)
	l.addRating("TMDB", m.Ratings.TMDB.Value, false)
	l.addRating("Rotten Tomatoes", m.Ratings.RottenTomatoes.Value, true)
	l.addRating("Metacritic", m.Ratings.Metacritic.Value, false)
	for k, v := range movieIDs(m) {
		l.ids[k] = cmp.Or(l.ids[k], v)
	}
	d.Movie = &MovieInfo{ID: m.ID, Monitored: m.Monitored, Status: m.Status, HasFile: m.HasFile,
		File: m.MovieFile.file(), Released: cmp.Or(m.DigitalRelease, m.PhysicalRelease)}
	l.profileID = m.Profile
	if m.TitleSlug != "" {
		l.link(Radarr, "/movie/"+url.PathEscape(m.TitleSlug))
	}
}

// profile names the quality profile.
func (l *lookup) profile(ctx context.Context) {
	app := Radarr
	if l.d.Series != nil {
		app = Sonarr
	} else if l.d.Movie == nil {
		return
	}
	if l.profileID == 0 {
		return
	}
	var p struct {
		Name string `json:"name"`
	}
	if err := l.s.arrGet(ctx, app, "/qualityprofile/"+strconv.Itoa(l.profileID), &p); err != nil {
		l.fail(appName(app), err)
		return
	}
	if app == Sonarr {
		l.d.Series.Profile = p.Name
	} else {
		l.d.Movie.Profile = p.Name
	}
}

// grabbed finds when the film or episode was last sent to a download client.
func (l *lookup) grabbed(ctx context.Context) {
	var path string
	switch {
	case l.d.Movie != nil:
		path = "/history/movie?eventType=1&movieId=" + strconv.Itoa(l.d.Movie.ID)
	case l.d.Series != nil && l.episodeID > 0 && l.d.Episode != nil:
		path = fmt.Sprintf("/history/series?eventType=1&seriesId=%d&seasonNumber=%d", l.d.Series.ID, l.season)
	default:
		return
	}
	var rows []struct {
		EpisodeID   int               `json:"episodeId"`
		Date        string            `json:"date"`
		SourceTitle string            `json:"sourceTitle"`
		EventType   string            `json:"eventType"`
		Data        map[string]string `json:"data"`
	}
	app := Radarr
	if l.d.Movie == nil {
		app = Sonarr
	}
	if err := l.s.arrGet(ctx, app, path, &rows); err != nil {
		l.fail(appName(app), err)
		return
	}
	var g *Grab
	for _, r := range rows {
		if r.EventType != "grabbed" || (app == Sonarr && r.EpisodeID != l.episodeID) {
			continue
		}
		if g == nil || r.Date > g.Date {
			g = &Grab{Date: r.Date, Indexer: r.Data["indexer"], Release: r.SourceTitle}
		}
	}
	if app == Radarr {
		l.d.Movie.Grabbed = g
	} else {
		l.d.Episode.Grabbed = g
	}
}

// Poster returns a poster: a Plex library image, or a series' or film's
// cover from Sonarr or Radarr. small asks for a thumbnail.
func (s *Service) Poster(ctx context.Context, plexPath, app string, id int, small bool) ([]byte, string, error) {
	if plexPath != "" {
		p, err := s.Plex(ctx)
		if err != nil {
			return nil, "", err
		}
		if small {
			return p.Photo(ctx, plexPath, 150, 225)
		}
		return p.Photo(ctx, plexPath, 300, 450)
	}
	size := 500
	if small {
		size = 250
	}
	a, err := s.Locate(ctx, app)
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/api/v3/mediacover/%d/poster-%d.jpg", a.Base, id, size), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("X-Api-Key", a.Key)
	res, err := s.HTTP.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	kind := res.Header.Get("Content-Type")
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(kind, "image/") {
		return nil, "", fmt.Errorf("%s poster: HTTP %d", appName(app), res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	return data, kind, err
}
