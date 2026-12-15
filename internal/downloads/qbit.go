package downloads

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/wiring"
)

// qbit reads qBittorrent's Web API, signed in with the app login. It bans an
// address after a few failed sign-ins, so after one failure dockarr waits
// for the login to change, or ten minutes, before trying again.
type qbit struct {
	hc *http.Client

	mu       sync.Mutex
	session  string // the base URL and login the cookie is for
	cookie   *http.Cookie
	failed   string // the base URL and login that last failed
	failedAt time.Time
	failure  error
}

// errQbitLogin means qBittorrent refused the app login.
var errQbitLogin = errors.New("qBittorrent refused the app login: use Deploy and configure in Settings → qBittorrent to set it again")

const qbitRetry = 10 * time.Minute

type qbitTorrent struct {
	Hash        string  `json:"hash"`
	Name        string  `json:"name"`
	State       string  `json:"state"`
	Size        int64   `json:"size"`
	Downloaded  int64   `json:"downloaded"`
	Completed   int64   `json:"completed"`
	Progress    float64 `json:"progress"`
	DLSpeed     int64   `json:"dlspeed"`
	UPSpeed     int64   `json:"upspeed"`
	ETA         int64   `json:"eta"`
	Category    string  `json:"category"`
	AddedOn     int64   `json:"added_on"`
	NumSeeds    int     `json:"num_seeds"`
	NumLeechs   int     `json:"num_leechs"`
	Ratio       float64 `json:"ratio"`
	Uploaded    int64   `json:"uploaded"`
	SeedingTime int64   `json:"seeding_time"`
	Tracker     string  `json:"tracker"`
}

// torrents lists every torrent.
func (q *qbit) torrents(ctx context.Context, a wiring.Access) ([]Download, error) {
	var list []qbitTorrent
	if err := q.call(ctx, a, "torrents/info", nil, &list); err != nil {
		return nil, err
	}
	items := make([]Download, 0, len(list))
	for _, t := range list {
		items = append(items, t.item())
	}
	return items, nil
}

func (t qbitTorrent) item() Download {
	eta := t.ETA
	if eta >= 8640000 || eta < 0 { // qBittorrent's "infinity"
		eta = -1
	}
	host := ""
	if u, err := url.Parse(t.Tracker); err == nil {
		host = u.Hostname()
	}
	it := Download{ID: strings.ToLower(t.Hash), Client: Qbit, Name: t.Name, State: qbitState(t.State), Status: t.State,
		Size: t.Size, Done: t.Completed, Progress: t.Progress, Down: t.DLSpeed, Up: t.UPSpeed, ETA: eta,
		Category: t.Category, Added: t.AddedOn, Seeds: t.NumSeeds, Peers: t.NumLeechs, Ratio: t.Ratio,
		Uploaded: t.Uploaded, SeedTime: t.SeedingTime, Tracker: host, Live: true}
	if it.State != Downloading {
		it.ETA = -1
	}
	if t.State == "missingFiles" {
		it.Message = "qBittorrent can't find its files: they were moved or deleted outside it"
	}
	return it
}

// qbitState maps qBittorrent's states (v4 and v5 names) to ours.
func qbitState(s string) string {
	switch s {
	case "downloading", "forcedDL", "metaDL", "forcedMetaDL":
		return Downloading
	case "stalledDL":
		return Stalled
	case "queuedDL":
		return Queued
	case "pausedDL", "stoppedDL":
		return Paused
	case "uploading", "forcedUP", "stalledUP", "queuedUP":
		return Seeding
	case "pausedUP", "stoppedUP":
		return Done
	case "error", "missingFiles":
		return Failed
	}
	return Checking // checkingDL, checkingUP, checkingResumeData, allocating, moving
}

// pause stops or starts a torrent. qBittorrent 5 calls these stop and
// start; version 4 called them pause and resume.
func (q *qbit) pause(ctx context.Context, a wiring.Access, hash string, pause bool) error {
	v5, v4 := "torrents/start", "torrents/resume"
	if pause {
		v5, v4 = "torrents/stop", "torrents/pause"
	}
	form := url.Values{"hashes": {hash}}
	err := q.call(ctx, a, v5, form, nil)
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusNotFound {
		err = q.call(ctx, a, v4, form, nil)
	}
	return err
}

// remove deletes a torrent, and with files, the files it downloaded.
func (q *qbit) remove(ctx context.Context, a wiring.Access, hash string, files bool) error {
	return q.call(ctx, a, "torrents/delete", url.Values{"hashes": {hash}, "deleteFiles": {strconv.FormatBool(files)}}, nil)
}

// recheck has qBittorrent check a torrent's files on disk again.
func (q *qbit) recheck(ctx context.Context, a wiring.Access, hash string) error {
	return q.call(ctx, a, "torrents/recheck", url.Values{"hashes": {hash}}, nil)
}

// call runs one API request, POSTing form when it isn't nil, signing in
// first when needed and once more if the session has expired.
func (q *qbit) call(ctx context.Context, a wiring.Access, path string, form url.Values, out any) error {
	for try := 0; ; try++ {
		c, err := q.login(ctx, a)
		if err != nil {
			return err
		}
		method, body := http.MethodGet, ""
		if form != nil {
			method, body = http.MethodPost, form.Encode()
		}
		req, err := http.NewRequestWithContext(ctx, method, a.Base+"/api/v2/"+path, strings.NewReader(body))
		if err != nil {
			return err
		}
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		req.AddCookie(c)
		err = do(q.hc, "qBittorrent", req, out)
		var se *statusError
		if try == 0 && errors.As(err, &se) && se.code == http.StatusForbidden {
			q.forget(c) // signed out, e.g. qBittorrent restarted
			continue
		}
		return err
	}
}

// login returns a session cookie, signing in when there's none for this
// address and login.
func (q *qbit) login(ctx context.Context, a wiring.Access) (*http.Cookie, error) {
	key := a.Base + "\x00" + a.User + "\x00" + a.Password
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.cookie != nil && q.session == key {
		return q.cookie, nil
	}
	if q.failed == key && time.Since(q.failedAt) < qbitRetry {
		return nil, q.failure
	}
	form := url.Values{"username": {a.User}, "password": {a.Password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.Base+"/api/v2/auth/login", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := q.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("reach qBittorrent: %w", err)
	}
	res.Body.Close()
	for _, c := range res.Cookies() {
		if res.StatusCode/100 == 2 && c.Value != "" { // 200 or, in version 5, 204
			q.session, q.cookie, q.failed = key, c, ""
			return c, nil
		}
	}
	q.failed, q.failedAt, q.failure = key, time.Now(), errQbitLogin
	if res.StatusCode == http.StatusForbidden {
		q.failure = errors.New("qBittorrent has blocked dockarr's address after failed sign-ins; it lifts the block after an hour")
	}
	return nil, q.failure
}

func (q *qbit) forget(c *http.Cookie) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.cookie == c {
		q.cookie = nil
	}
}
