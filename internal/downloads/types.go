// Package downloads shows what the download clients are doing. qBittorrent
// and SABnzbd give the live numbers (progress, speed, time left); Sonarr and
// Radarr say what each download is (show and episode, or film; quality;
// indexer; import status) and what's still wanted. Downloads are matched on
// the ID the apps record for them: the torrent hash or SABnzbd's job ID.
package downloads

import "time"

// The download clients.
const (
	Qbit = "qbittorrent"
	Sab  = "sabnzbd"
)

// The apps that send downloads to the clients.
const (
	Sonarr = "sonarr"
	Radarr = "radarr"
)

// A download's state, simplified from each client's own.
const (
	Downloading = "downloading"
	Stalled     = "stalled" // a torrent with no peers sending to it
	Queued      = "queued"
	Paused      = "paused"
	Checking    = "checking"   // checking files, allocating or moving
	Processing  = "processing" // SABnzbd verifying, repairing or unpacking
	Seeding     = "seeding"
	Done        = "done" // complete and not seeding
	Failed      = "failed"
)

// Snapshot is everything the Downloads page shows live.
type Snapshot struct {
	Clients []DownloadClient `json:"clients"`
	Items   []Download       `json:"items"`
	Errors  []string         `json:"errors" doc:"Why Sonarr or Radarr couldn't be read"`
	Time    time.Time        `json:"time"`
}

// DownloadClient is a download client that's turned on.
type DownloadClient struct {
	ID   string `json:"id" enum:"qbittorrent,sabnzbd"`
	Name string `json:"name"`
	Down int64  `json:"down" doc:"Download speed, bytes per second"`
	Up   int64  `json:"up" doc:"Upload speed, bytes per second"`
	// Paused is SABnzbd's whole queue being paused.
	Paused      bool   `json:"paused"`
	PauseReason string `json:"pauseReason,omitempty" doc:"Why SABnzbd paused its queue, when it paused itself for lack of space"`
	VPN         bool   `json:"vpn" doc:"Its traffic goes through the VPN"`
	Error       string `json:"error,omitempty" doc:"Why dockarr can't read it"`
}

// Download is one download.
type Download struct {
	ID       string  `json:"id" doc:"The torrent's hash, or SABnzbd's job ID"`
	Client   string  `json:"client" enum:"qbittorrent,sabnzbd"`
	Name     string  `json:"name" doc:"The release name"`
	State    string  `json:"state" enum:"downloading,stalled,queued,paused,checking,processing,seeding,done,failed"`
	Status   string  `json:"status" doc:"The client's own state, e.g. stalledDL or Extracting"`
	Message  string  `json:"message,omitempty" doc:"The client's error or progress message"`
	Size     int64   `json:"size"`
	Done     int64   `json:"done" doc:"Bytes downloaded"`
	Progress float64 `json:"progress" minimum:"0" maximum:"1"`
	Down     int64   `json:"down" doc:"Bytes per second"`
	Up       int64   `json:"up" doc:"Bytes per second"`
	ETA      int64   `json:"eta" doc:"Seconds left; -1 when unknown"`
	Category string  `json:"category"`
	Added    int64   `json:"added" doc:"Unix time"`
	Seeds    int     `json:"seeds"`
	Peers    int     `json:"peers"`
	Ratio    float64 `json:"ratio"`
	Uploaded int64   `json:"uploaded" doc:"Bytes uploaded"`
	SeedTime int64   `json:"seedTime" doc:"Seconds spent seeding"`
	Tracker  string  `json:"tracker" doc:"The tracker's host name"`
	// Live is false when the client couldn't be read and the numbers come
	// from Sonarr or Radarr, which refresh about once a minute.
	Live  bool       `json:"live"`
	Media *MediaInfo `json:"media,omitempty" doc:"What it is, when Sonarr or Radarr sent it"`
}

// MediaInfo is what Sonarr or Radarr says a download is.
type MediaInfo struct {
	App    string `json:"app" enum:"sonarr,radarr"`
	ItemID int    `json:"itemId" doc:"The series' or film's ID in the app"`
	// EpisodeID is set when the download is one episode.
	EpisodeID int    `json:"episodeId,omitempty" doc:"The episode's ID in Sonarr, for a single episode"`
	Title     string `json:"title" doc:"The series, or the film and its year"`
	Detail    string `json:"detail" doc:"e.g. S04E10 · Title, or S04 · 10 episodes"`
	Quality   string `json:"quality"`
	Indexer   string `json:"indexer"`
	// State is the app's tracked state: downloading, importPending,
	// importBlocked, importing, failedPending and so on.
	State    string   `json:"state"`
	Health   string   `json:"health" enum:"ok,warning,error"`
	Messages []string `json:"messages"`
	// Clearable is a finished download the app finds nothing to import
	// from, which can be taken off its queue.
	Clearable bool `json:"clearable" doc:"Finished, and the app finds nothing to import from it: it can be cleared from the app's queue"`
}

// WantedPage is a page of what Sonarr or Radarr still wants.
type WantedPage struct {
	Total int      `json:"total"`
	Items []Wanted `json:"items"`
}

// Wanted is a missing episode or film, or one below its quality target.
type Wanted struct {
	App       string `json:"app" enum:"sonarr,radarr"`
	ID        int    `json:"id" doc:"The episode's or film's ID in the app"`
	ItemID    int    `json:"itemId" doc:"The series' or film's ID in the app"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	Date      string `json:"date" doc:"Air or release date, RFC 3339; empty when unknown"`
	Available bool   `json:"available" doc:"Released, so it can be found"`
	Quality   string `json:"quality,omitempty" doc:"The episode file's quality, below the target (Sonarr only)"`
	Searched  string `json:"searched,omitempty" doc:"When the app last searched for it"`
}

// Finished is a finished download: imported or failed.
type Finished struct {
	App       string `json:"app" enum:"sonarr,radarr"`
	ItemID    int    `json:"itemId" doc:"The series' or film's ID in the app"`
	EpisodeID int    `json:"episodeId,omitempty" doc:"The episode's ID in Sonarr"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	Release   string `json:"release"`
	Quality   string `json:"quality"`
	Client    string `json:"client"`
	Kind      string `json:"kind" enum:"imported,failed"`
	Message   string `json:"message,omitempty"`
	Size      int64  `json:"size"`
	Date      string `json:"date"`
}
