package downloads

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type quality struct {
	Quality struct {
		Name string `json:"name"`
	} `json:"quality"`
}

type episode struct {
	ID            int    `json:"id"`
	SeasonNumber  int    `json:"seasonNumber"`
	EpisodeNumber int    `json:"episodeNumber"`
	Title         string `json:"title"`
	AirDateUTC    string `json:"airDateUtc"`
	HasFile       bool   `json:"hasFile"`
}

type series struct {
	Title string `json:"title"`
}

type movie struct {
	ID              int    `json:"id"`
	Title           string `json:"title"`
	Year            int    `json:"year"`
	IsAvailable     bool   `json:"isAvailable"`
	DigitalRelease  string `json:"digitalRelease"`
	PhysicalRelease string `json:"physicalRelease"`
	InCinemas       string `json:"inCinemas"`
	LastSearchTime  string `json:"lastSearchTime"`
	HasFile         bool   `json:"hasFile"`
}

func (m movie) title() string {
	if m.Year > 0 {
		return fmt.Sprintf("%s (%d)", m.Title, m.Year)
	}
	return m.Title
}

// queueRecord is one entry in Sonarr's or Radarr's queue. A season pack is
// one entry per episode, all with the same download ID.
type queueRecord struct {
	ID             int     `json:"id"`
	DownloadID     string  `json:"downloadId"`
	Title          string  `json:"title"`
	Size           float64 `json:"size"`
	SizeLeft       float64 `json:"sizeleft"`
	TimeLeft       string  `json:"timeleft"`
	Status         string  `json:"status"`
	Health         string  `json:"trackedDownloadStatus"`
	State          string  `json:"trackedDownloadState"`
	ErrorMessage   string  `json:"errorMessage"`
	Client         string  `json:"downloadClient"`
	Indexer        string  `json:"indexer"`
	Protocol       string  `json:"protocol"`
	Added          string  `json:"added"`
	Quality        quality `json:"quality"`
	StatusMessages []struct {
		Title    string   `json:"title"`
		Messages []string `json:"messages"`
	} `json:"statusMessages"`
	SeriesID int      `json:"seriesId"`
	MovieID  int      `json:"movieId"`
	Episode  *episode `json:"episode"`
	Series   *series  `json:"series"`
	Movie    *movie   `json:"movie"`
}

// tracked is one download in an app's queue.
type tracked struct {
	app string
	// downloadID is the ID as the app has it (a torrent hash in capitals).
	downloadID string
	queueIDs   []int
	media      MediaInfo
	episodes   []episode
	// item is the app's own view of the download, used when the client
	// can't be read.
	item Download
	// inLibrary says every episode (or the film) it's for has a file.
	inLibrary bool
}

// queue reads an app's queue, grouped by download.
func (a arr) queue(ctx context.Context) (map[string]*tracked, error) {
	q := url.Values{"page": {"1"}, "pageSize": {"500"}}
	if a.app == Sonarr {
		q.Set("includeSeries", "true")
		q.Set("includeEpisode", "true")
	} else {
		q.Set("includeMovie", "true")
	}
	var page struct {
		Records []queueRecord `json:"records"`
	}
	if err := a.get(ctx, "/queue?"+q.Encode(), &page); err != nil {
		return nil, err
	}
	out := map[string]*tracked{}
	for _, r := range page.Records {
		if r.DownloadID == "" {
			continue // e.g. a release waiting out its delay profile
		}
		key := strings.ToLower(r.DownloadID)
		t := out[key]
		if t == nil {
			t = &tracked{app: a.app, downloadID: r.DownloadID, item: r.item(), inLibrary: r.Movie != nil && r.Movie.HasFile || r.Episode != nil}
			t.media = MediaInfo{App: a.app, ItemID: r.SeriesID + r.MovieID, Quality: r.Quality.Quality.Name,
				Indexer: r.Indexer, State: r.State, Health: health(r.Health), Messages: messages(r)}
			if r.Movie != nil {
				t.media.Title = r.Movie.title()
			}
			if r.Series != nil {
				t.media.Title = r.Series.Title
			}
			out[key] = t
		}
		t.queueIDs = append(t.queueIDs, r.ID)
		if r.Episode != nil {
			t.episodes = append(t.episodes, *r.Episode)
			t.inLibrary = t.inLibrary && r.Episode.HasFile
		}
	}
	for _, t := range out {
		t.media.Clearable = t.clearable()
		t.media.Detail = episodes(t.episodes)
		if len(t.episodes) == 1 {
			t.media.EpisodeID = t.episodes[0].ID
		}
	}
	return out, nil
}

// grabs reads the app's latest n grabs by download ID, to name torrents it
// has already imported: they've left its queue but still seed.
func (a arr) grabs(ctx context.Context, n int) (map[string]MediaInfo, error) {
	q := url.Values{"page": {"1"}, "pageSize": {strconv.Itoa(n)}, "sortKey": {"date"}, "sortDirection": {"descending"},
		"eventType": {"1"}} // grabbed
	if a.app == Sonarr {
		q.Set("includeSeries", "true")
		q.Set("includeEpisode", "true")
	} else {
		q.Set("includeMovie", "true")
	}
	var res struct {
		Records []struct {
			DownloadID string            `json:"downloadId"`
			Quality    quality           `json:"quality"`
			Data       map[string]string `json:"data"`
			SeriesID   int               `json:"seriesId"`
			MovieID    int               `json:"movieId"`
			Episode    *episode          `json:"episode"`
			Series     *series           `json:"series"`
			Movie      *movie            `json:"movie"`
		} `json:"records"`
	}
	if err := a.get(ctx, "/history?"+q.Encode(), &res); err != nil {
		return nil, err
	}
	media := map[string]MediaInfo{}
	eps := map[string][]episode{}
	for _, r := range res.Records {
		key := strings.ToLower(r.DownloadID)
		if key == "" {
			continue
		}
		if _, ok := media[key]; !ok {
			m := MediaInfo{App: a.app, ItemID: r.SeriesID + r.MovieID, Quality: r.Quality.Quality.Name,
				Indexer: r.Data["indexer"], State: "imported", Health: "ok", Messages: []string{}}
			switch {
			case r.Movie != nil:
				m.Title = r.Movie.title()
			case r.Series != nil:
				m.Title = r.Series.Title
			}
			media[key] = m
		}
		if r.Episode != nil {
			eps[key] = append(eps[key], *r.Episode)
		}
	}
	for key, m := range media {
		m.Detail = episodes(eps[key])
		if len(eps[key]) == 1 {
			m.EpisodeID = eps[key][0].ID
		}
		media[key] = m
	}
	return media, nil
}

func (r queueRecord) item() Download {
	it := Download{ID: r.DownloadID, Client: Sab, Name: r.Title, Status: r.Status, Size: int64(r.Size),
		Done: int64(r.Size - r.SizeLeft), ETA: timespan(r.TimeLeft), Message: r.ErrorMessage}
	if r.Protocol == "torrent" {
		it.ID, it.Client = strings.ToLower(r.DownloadID), Qbit
	}
	if r.Size > 0 {
		it.Progress = (r.Size - r.SizeLeft) / r.Size
	}
	if t, err := time.Parse(time.RFC3339, r.Added); err == nil {
		it.Added = t.Unix()
	}
	switch r.Status {
	case "downloading":
		it.State = Downloading
	case "paused":
		it.State = Paused
	case "completed":
		it.State = Done
	case "failed":
		it.State = Failed
	default:
		it.State = Queued // queued, delay, downloadClientUnavailable, warning
	}
	return it
}

func health(s string) string {
	if s == "warning" || s == "error" {
		return s
	}
	return "ok"
}

// messages flattens the app's status messages, e.g. why it can't import.
func messages(r queueRecord) []string {
	out := []string{}
	add := func(m string) {
		if m = strings.TrimSpace(m); m != "" && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	for _, m := range r.StatusMessages {
		if len(m.Messages) == 0 {
			add(m.Title)
		}
		for _, s := range m.Messages {
			add(s)
		}
	}
	add(r.ErrorMessage)
	return out
}

// episodes describes a download's episodes: S04E10 · Title, or S04 · 10
// episodes for a season pack.
func episodes(eps []episode) string {
	switch {
	case len(eps) == 0:
		return ""
	case len(eps) == 1:
		return episodeCode(eps[0]) + " · " + eps[0].Title
	}
	for _, e := range eps {
		if e.SeasonNumber != eps[0].SeasonNumber {
			return fmt.Sprintf("%d episodes", len(eps))
		}
	}
	return fmt.Sprintf("S%02d · %d episodes", eps[0].SeasonNumber, len(eps))
}

func episodeCode(e episode) string {
	return fmt.Sprintf("S%02dE%02d", e.SeasonNumber, e.EpisodeNumber)
}

// timespan parses a .NET time span, e.g. 00:02:20 or 1.02:03:04, into
// seconds; -1 when there's none.
func timespan(s string) int64 {
	days := int64(0)
	if d, rest, ok := strings.Cut(s, "."); ok && !strings.Contains(d, ":") {
		days, _ = strconv.ParseInt(d, 10, 64)
		s = rest
	}
	secs := clock(s)
	if secs < 0 {
		return -1
	}
	return days*86400 + secs
}

// wanted reads a page of missing items, or ones below their quality target
// (kind "cutoff").
func (a arr) wanted(ctx context.Context, kind string, page, size int) (WantedPage, error) {
	q := url.Values{"page": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(size)}, "monitored": {"true"}}
	if a.app == Sonarr {
		q.Set("sortKey", "episodes.airDateUtc")
		q.Set("sortDirection", "descending")
		q.Set("includeSeries", "true")
		q.Set("includeEpisodeFile", "true")
	} else {
		q.Set("sortKey", "movieMetadata.sortTitle")
		q.Set("sortDirection", "ascending")
	}
	var res struct {
		Total   int               `json:"totalRecords"`
		Records []json.RawMessage `json:"records"`
	}
	if err := a.get(ctx, "/wanted/"+kind+"?"+q.Encode(), &res); err != nil {
		return WantedPage{}, err
	}
	out := WantedPage{Total: res.Total, Items: []Wanted{}}
	for _, raw := range res.Records {
		var w Wanted
		var err error
		if a.app == Sonarr {
			w, err = wantedEpisode(raw)
		} else {
			w, err = wantedMovie(raw)
		}
		if err != nil {
			return WantedPage{}, fmt.Errorf("%s: unexpected answer: %w", appName(a.app), err)
		}
		out.Items = append(out.Items, w)
	}
	return out, nil
}

func wantedEpisode(raw json.RawMessage) (Wanted, error) {
	var r struct {
		episode
		SeriesID       int     `json:"seriesId"`
		Series         *series `json:"series"`
		LastSearchTime string  `json:"lastSearchTime"`
		EpisodeFile    *struct {
			Quality quality `json:"quality"`
		} `json:"episodeFile"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return Wanted{}, err
	}
	w := Wanted{App: Sonarr, ID: r.ID, ItemID: r.SeriesID, Detail: episodeCode(r.episode) + " · " + r.episode.Title, Date: r.AirDateUTC,
		Searched: r.LastSearchTime}
	if r.Series != nil {
		w.Title = r.Series.Title
	}
	at, err := time.Parse(time.RFC3339, r.AirDateUTC)
	w.Available = err == nil && at.Before(time.Now())
	if r.EpisodeFile != nil {
		w.Quality = r.EpisodeFile.Quality.Quality.Name
	}
	return w, nil
}

func wantedMovie(raw json.RawMessage) (Wanted, error) {
	var m movie
	if err := json.Unmarshal(raw, &m); err != nil {
		return Wanted{}, err
	}
	w := Wanted{App: Radarr, ID: m.ID, ItemID: m.ID, Title: m.title(), Available: m.IsAvailable, Searched: m.LastSearchTime,
		Date: firstOf(m.DigitalRelease, m.PhysicalRelease, m.InCinemas)}
	return w, nil
}

func firstOf(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

// recent reads the latest imports and failed downloads.
func (a arr) recent(ctx context.Context, n int) ([]Finished, error) {
	q := url.Values{"page": {"1"}, "pageSize": {strconv.Itoa(n)}, "sortKey": {"date"}, "sortDirection": {"descending"},
		"eventType": {"3", "4"}} // downloadFolderImported, downloadFailed
	if a.app == Sonarr {
		q.Set("includeSeries", "true")
		q.Set("includeEpisode", "true")
	} else {
		q.Set("includeMovie", "true")
	}
	var res struct {
		Records []struct {
			SourceTitle string            `json:"sourceTitle"`
			Quality     quality           `json:"quality"`
			Date        string            `json:"date"`
			EventType   string            `json:"eventType"`
			Data        map[string]string `json:"data"`
			SeriesID    int               `json:"seriesId"`
			EpisodeID   int               `json:"episodeId"`
			MovieID     int               `json:"movieId"`
			Episode     *episode          `json:"episode"`
			Series      *series           `json:"series"`
			Movie       *movie            `json:"movie"`
		} `json:"records"`
	}
	if err := a.get(ctx, "/history?"+q.Encode(), &res); err != nil {
		return nil, err
	}
	out := []Finished{}
	for _, r := range res.Records {
		size, _ := strconv.ParseInt(r.Data["size"], 10, 64)
		e := Finished{App: a.app, ItemID: r.SeriesID + r.MovieID, EpisodeID: r.EpisodeID, Release: r.SourceTitle, Quality: r.Quality.Quality.Name, Date: r.Date, Size: size,
			Client: firstOf(r.Data["downloadClientName"], r.Data["downloadClient"]), Kind: "imported"}
		if r.EventType == "downloadFailed" {
			e.Kind, e.Message = "failed", r.Data["message"]
		}
		switch {
		case r.Movie != nil:
			e.Title = r.Movie.title()
		case r.Series != nil:
			e.Title = r.Series.Title
		}
		if r.Episode != nil {
			e.Detail = episodeCode(*r.Episode) + " · " + r.Episode.Title
		}
		out = append(out, e)
	}
	return out, nil
}

// search asks the app to search the indexers for these episodes or films,
// or with none, for everything missing (or below target, kind "cutoff").
func (a arr) search(ctx context.Context, kind string, ids []int) error {
	cmd := map[string]any{}
	switch {
	case len(ids) > 0 && a.app == Sonarr:
		cmd["name"], cmd["episodeIds"] = "EpisodeSearch", ids
	case len(ids) > 0:
		cmd["name"], cmd["movieIds"] = "MoviesSearch", ids
	case a.app == Sonarr && kind == "cutoff":
		cmd["name"] = "CutoffUnmetEpisodeSearch"
	case a.app == Sonarr:
		cmd["name"] = "MissingEpisodeSearch"
	case kind == "cutoff":
		cmd["name"] = "CutoffUnmetMoviesSearch"
	default:
		cmd["name"] = "MissingMoviesSearch"
	}
	return a.send(ctx, http.MethodPost, "/command", cmd)
}

// remove takes queue entries out of the app and deletes the download from
// its client. With blocklist, the app won't grab that release again and
// searches for another.
func (a arr) remove(ctx context.Context, ids []int, blocklist bool) error {
	q := url.Values{"removeFromClient": {"true"}, "blocklist": {strconv.FormatBool(blocklist)}, "skipRedownload": {"false"}}
	return a.send(ctx, http.MethodDelete, "/queue/bulk?"+q.Encode(), map[string]any{"ids": ids})
}
