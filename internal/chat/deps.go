package chat

import (
	"context"
	"net"
	"time"

	"github.com/empus/dockarr/internal/downloads"
	"github.com/empus/dockarr/internal/notify"
	"github.com/empus/dockarr/internal/requests"
	"github.com/empus/dockarr/internal/secrets"
	"github.com/empus/dockarr/internal/setup"
	"github.com/empus/dockarr/internal/store"
)

// Deps are what the bots read and act on. main wires them; tests fake them.
type Deps struct {
	Store   store.Store
	Box     *secrets.Box
	Version string
	Build   Build
	// Notify sends to Discord and Pushover only, for the bots' own
	// problems (a bot that can't connect can't report it on IRC).
	Notify    func(context.Context, notify.Message) error
	Downloads Downloads
	Seerr     Seerr
	System    System
}

// Build is what dockarr was built from, for the version command. Empty
// fields weren't recorded (a build outside make or the release workflow).
type Build struct {
	Commit    string    // the full commit hash
	Committed time.Time // when that commit was made
	Started   time.Time // when this dockarr started
}

// Downloads reads the download clients and Sonarr's and Radarr's queues.
type Downloads interface {
	Snapshot(ctx context.Context) downloads.Snapshot
	Recent(ctx context.Context, n int) ([]downloads.Finished, error)
	Upcoming(ctx context.Context, days int) ([]downloads.Episode, error)
}

// Seerr is what the bots use of Seerr.
type Seerr interface {
	Users(ctx context.Context) ([]requests.SeerrUser, error)
	Search(ctx context.Context, query string) ([]requests.Result, error)
	Show(ctx context.Context, tmdbID int) (requests.Show, error)
	MovieStatus(ctx context.Context, tmdbID int) (requests.Result, error)
	Request(ctx context.Context, asUser int, r requests.NewRequest) (requests.Created, error)
	Find(ctx context.Context, q requests.Query) ([]requests.Request, error)
	Decide(ctx context.Context, id int, approve bool) error
	PublicURL(ctx context.Context) string
}

// AppHealth is one of the stack's apps.
type AppHealth struct {
	ID      string
	Name    string
	State   string // running, restarting, exited…
	Health  string // healthy, unhealthy, starting, or "" without a health check
	Version string // the image tag
	Problem string // an unresolved self-heal problem, if any
	Since   time.Time
}

// Stream is someone watching something on Plex.
type Stream struct {
	User, Title, State, Quality string
	Progress                    float64
	Transcode                   bool
}

// Added is something recently added to Plex.
type Added struct {
	Title, Type string
	At          time.Time
}

// System is the rest of dockarr: the apps, storage, the VPN, Plex.
type System interface {
	Health(ctx context.Context) ([]AppHealth, error)
	Storage(ctx context.Context) (setup.Storage, error)
	VPN(ctx context.Context) setup.VPNStatus
	// Restart restarts one of the stack's apps, by ID.
	Restart(ctx context.Context, app string) error
	// Recheck runs a self-heal round now, and reports false when one was
	// already running or setup is busy.
	Recheck(ctx context.Context) bool
	Streams(ctx context.Context) ([]Stream, error)
	RecentlyAdded(ctx context.Context, n int) ([]Added, error)
	// GluetunProxy opens connections to gluetun's HTTP proxy and gives its
	// login, or says why the bots can't use it.
	GluetunProxy(ctx context.Context) (open func(context.Context) (net.Conn, error), user, pass string, err error)
	// Location is dockarr's time zone setting.
	Location(ctx context.Context) *time.Location
}
