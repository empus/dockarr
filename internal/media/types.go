package media

// Details is everything dockarr can find about one film, show, episode or
// other library item, from Plex, Tautulli, Sonarr or Radarr, and Seerr.
// Sections an app couldn't fill are nil.
type Details struct {
	Kind      string   `json:"kind" enum:"movie,show,season,episode,artist,album,track,photo,other"`
	Title     string   `json:"title" doc:"The film, show or artist"`
	Subtitle  string   `json:"subtitle,omitempty" doc:"e.g. S02E05 · Title, Season 2, or an album"`
	Year      int      `json:"year,omitempty"`
	Summary   string   `json:"summary,omitempty"`
	Tagline   string   `json:"tagline,omitempty"`
	Poster    string   `json:"poster,omitempty" doc:"A URL for its poster: dockarr's, or TMDB's for an item only Seerr has"`
	Minutes   int      `json:"minutes,omitempty" doc:"Running time"`
	Rated     string   `json:"rated,omitempty" doc:"Content rating, e.g. PG-13"`
	Genres    []string `json:"genres"`
	Studio    string   `json:"studio,omitempty" doc:"The studio, or a show's network"`
	Directors []string `json:"directors"`
	Cast      []string `json:"cast" doc:"The first few cast members"`
	Ratings   []Rating `json:"ratings"`
	Links     []Link   `json:"links" doc:"Where to open it"`

	Plex    *PlexInfo    `json:"plex,omitempty"`
	Episode *EpisodeInfo `json:"episode,omitempty"`
	Series  *SeriesInfo  `json:"series,omitempty" doc:"From Sonarr"`
	Movie   *MovieInfo   `json:"movie,omitempty" doc:"From Radarr"`
	Request *RequestInfo `json:"request,omitempty" doc:"From Seerr"`
	Errors  []string     `json:"errors" doc:"Why an app couldn't be read"`
}

// Rating is a score from one source.
type Rating struct {
	Source string `json:"source" doc:"e.g. IMDb, Rotten Tomatoes"`
	Value  string `json:"value" doc:"e.g. 8.3 or 93%"`
}

// Link opens the item in an app.
type Link struct {
	App string `json:"app" enum:"plex,sonarr,radarr,seerr"`
	// URL is absolute for Plex (its own web app on the LAN), and a path on
	// the app's web address for the others.
	URL string `json:"url"`
}

// PlexInfo is the item in the Plex library, with who watched it.
type PlexInfo struct {
	Key      string `json:"key" doc:"Plex's rating key"`
	Library  string `json:"library,omitempty"`
	Added    int64  `json:"added,omitempty" doc:"Unix time"`
	File     *File  `json:"file,omitempty" doc:"A movie's, episode's or track's file"`
	Episodes int    `json:"episodes,omitempty" doc:"A show's or season's episodes in the library"`
	Watched  int    `json:"watched,omitempty" doc:"Of those, how many the server's owner has watched"`
	// Counted, Plays, Seconds, Last and Watchers come from Tautulli.
	Counted  bool      `json:"counted" doc:"Tautulli's plays were read"`
	Plays    int       `json:"plays"`
	Seconds  int       `json:"seconds" doc:"Total watch time"`
	Last     int64     `json:"last,omitempty" doc:"Unix time of the latest play"`
	Watchers []Watcher `json:"watchers" doc:"Who watched it, most plays first"`
}

// File is a media file.
type File struct {
	Resolution string `json:"resolution,omitempty" doc:"e.g. 1080p or 4K"`
	Video      string `json:"video,omitempty" doc:"Video codec"`
	Audio      string `json:"audio,omitempty" doc:"Audio codec and channels, e.g. EAC3 5.1"`
	Quality    string `json:"quality,omitempty" doc:"Sonarr's or Radarr's quality, e.g. Bluray-1080p"`
	Group      string `json:"group,omitempty" doc:"Release group"`
	Size       int64  `json:"size,omitempty"`
	Bitrate    int    `json:"bitrate,omitempty" doc:"kbit/s"`
}

// Watcher is one Plex user's plays of the item.
type Watcher struct {
	Name  string `json:"name"`
	Plays int    `json:"plays"`
}

// EpisodeInfo is one episode, from Sonarr or else Plex.
type EpisodeInfo struct {
	Season  int    `json:"season"`
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Aired   string `json:"aired,omitempty" doc:"RFC 3339 or YYYY-MM-DD"`
	Summary string `json:"summary,omitempty"`
	HasFile bool   `json:"hasFile"`
	File    *File  `json:"file,omitempty"`
	Grabbed *Grab  `json:"grabbed,omitempty"`
}

// Grab is when Sonarr or Radarr last sent a release to a download client.
type Grab struct {
	Date    string `json:"date"`
	Indexer string `json:"indexer,omitempty"`
	Release string `json:"release,omitempty"`
}

// SeriesInfo is a show in Sonarr.
type SeriesInfo struct {
	ID        int      `json:"id"`
	Monitored bool     `json:"monitored"`
	Status    string   `json:"status" doc:"continuing, ended or upcoming"`
	Profile   string   `json:"profile,omitempty" doc:"Quality profile"`
	Seasons   []Season `json:"seasons"`
	Size      int64    `json:"size" doc:"On disk"`
	Next      string   `json:"next,omitempty" doc:"Next episode's air time, RFC 3339"`
}

// Season is one season's episodes in Sonarr.
type Season struct {
	Number    int  `json:"number"`
	Have      int  `json:"have" doc:"Episodes with a file"`
	Total     int  `json:"total" doc:"Monitored episodes that have aired"`
	Monitored bool `json:"monitored"`
}

// MovieInfo is a film in Radarr.
type MovieInfo struct {
	ID        int    `json:"id"`
	Monitored bool   `json:"monitored"`
	Status    string `json:"status" doc:"announced, inCinemas or released"`
	Profile   string `json:"profile,omitempty" doc:"Quality profile"`
	HasFile   bool   `json:"hasFile"`
	File      *File  `json:"file,omitempty"`
	Released  string `json:"released,omitempty" doc:"Digital or physical release date, RFC 3339"`
	Grabbed   *Grab  `json:"grabbed,omitempty"`
}

// RequestInfo is who asked for it in Seerr.
type RequestInfo struct {
	By     string `json:"by"`
	Date   string `json:"date" doc:"RFC 3339"`
	Status string `json:"status" enum:"pending,approved,declined,failed,completed"`
	Count  int    `json:"count" doc:"Requests for it, of which this is the latest"`
}
