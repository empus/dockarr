package downloads

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/empus/dockarr/internal/wiring"
)

// Locate returns how to reach an app, or wiring.ErrDisabled when it's off.
type Locate func(ctx context.Context, id string) (wiring.Access, error)

// Hub reads the clients every Interval and the apps' queues every ArrEvery,
// but only while someone is subscribed (the Downloads page is open).
type Hub struct {
	locate Locate
	hc     *http.Client
	qbit   *qbit
	sab    sab
	// Interval is how often the clients are read; ArrEvery how often
	// Sonarr's and Radarr's queues are (they refresh about once a minute).
	Interval, ArrEvery time.Duration

	mu   sync.Mutex
	subs map[chan Snapshot]struct{}
	last Snapshot
	stop context.CancelFunc
	poke chan struct{}
}

// New returns a hub that finds the apps with locate.
func New(locate Locate) *Hub {
	hc := &http.Client{Timeout: 10 * time.Second}
	return &Hub{locate: locate, hc: hc, qbit: &qbit{hc: hc}, sab: sab{hc: hc},
		Interval: 2 * time.Second, ArrEvery: 10 * time.Second,
		subs: map[chan Snapshot]struct{}{}, poke: make(chan struct{}, 1)}
}

// Subscribe returns a channel of snapshots, starting with the latest, and a
// function to unsubscribe. Reading stops when the last subscriber leaves.
func (h *Hub) Subscribe() (<-chan Snapshot, func()) {
	ch := make(chan Snapshot, 1)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.subs[ch] = struct{}{}
	if h.stop == nil {
		ctx, cancel := context.WithCancel(context.Background())
		h.stop, h.last = cancel, Snapshot{}
		go h.run(ctx)
	} else if !h.last.Time.IsZero() {
		ch <- h.last
	}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs, ch)
		if len(h.subs) == 0 && h.stop != nil {
			h.stop()
			h.stop = nil
		}
	}
}

// Snapshot returns the latest snapshot, reading everything once when no one
// is subscribed.
func (h *Hub) Snapshot(ctx context.Context) Snapshot {
	h.mu.Lock()
	last, running := h.last, h.stop != nil
	h.mu.Unlock()
	if running && !last.Time.IsZero() {
		return last
	}
	snap, _ := h.read(ctx, nil)
	return snap
}

// Poke reads everything again now, e.g. after an action.
func (h *Hub) Poke() {
	select {
	case h.poke <- struct{}{}:
	default:
	}
}

func (h *Hub) run(ctx context.Context) {
	tick := time.NewTicker(h.Interval)
	defer tick.Stop()
	var queues *arrQueues
	var at time.Time
	for {
		if time.Since(at) >= h.ArrEvery {
			queues, at = nil, time.Now()
		}
		snap, q := h.read(ctx, queues)
		if ctx.Err() != nil {
			return
		}
		queues = q
		h.publish(snap)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-h.poke:
			at = time.Time{}
		}
	}
}

func (h *Hub) publish(snap Snapshot) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.last = snap
	for ch := range h.subs {
		select { // drop a stale snapshot the subscriber hasn't taken yet
		case <-ch:
		default:
		}
		ch <- snap
	}
}

// arrQueues is what Sonarr's and Radarr's queues hold, by download ID.
type arrQueues struct {
	byID   map[string]*tracked
	errors []string
}

// read reads the clients, and the apps' queues unless given, and joins them.
func (h *Hub) read(ctx context.Context, queues *arrQueues) (Snapshot, *arrQueues) {
	type result struct {
		client DownloadClient
		items  []Download
		err    error
		off    bool
	}
	var wg sync.WaitGroup
	results := make([]result, 2)
	for i, id := range []string{Qbit, Sab} {
		wg.Go(func() {
			r := &results[i]
			a, err := h.locate(ctx, id)
			if errors.Is(err, wiring.ErrDisabled) {
				r.off = true
				return
			}
			r.client = DownloadClient{ID: id, Name: appName(id), VPN: a.VPN}
			if err == nil {
				switch id {
				case Qbit:
					r.items, err = h.qbit.torrents(ctx, a)
				case Sab:
					r.client, r.items, err = h.sab.items(ctx, a)
				}
			}
			r.err = err
		})
	}
	if queues == nil {
		queues = h.queues(ctx)
	}
	wg.Wait()

	snap := Snapshot{Clients: []DownloadClient{}, Items: []Download{}, Errors: queues.errors, Time: time.Now()}
	read := map[string]bool{}
	for _, r := range results {
		if r.off {
			continue
		}
		if r.err != nil {
			r.client.Error = r.err.Error()
		}
		read[r.client.ID] = r.err == nil
		for _, it := range r.items {
			r.client.Up += it.Up
			if r.client.ID == Qbit {
				r.client.Down += it.Down
			}
		}
		snap.Clients = append(snap.Clients, r.client)
		snap.Items = append(snap.Items, r.items...)
	}
	snap.Items = join(snap.Items, queues.byID, read)
	return snap, queues
}

// queues reads Sonarr's and Radarr's queues; an app that's off or can't be
// read adds nothing.
func (h *Hub) queues(ctx context.Context) *arrQueues {
	out := &arrQueues{byID: map[string]*tracked{}, errors: []string{}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, id := range []string{Sonarr, Radarr} {
		wg.Go(func() {
			a, err := h.arr(ctx, id)
			var q map[string]*tracked
			if err == nil {
				q, err = a.queue(ctx)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if !errors.Is(err, wiring.ErrDisabled) {
					out.errors = append(out.errors, appName(id)+": "+err.Error())
				}
				return
			}
			for k, t := range q {
				out.byID[k] = t
			}
		})
	}
	wg.Wait()
	slices.Sort(out.errors)
	return out
}

func (h *Hub) arr(ctx context.Context, app string) (arr, error) {
	a, err := h.locate(ctx, app)
	if err != nil {
		return arr{}, err
	}
	return arr{hc: h.hc, app: app, base: a.Base, key: a.Key}, nil
}

// join labels each download with what Sonarr or Radarr says it is. A
// download the apps still track but its client couldn't be read is shown
// with the apps' numbers. SABnzbd's finished jobs stay only while an app
// still has to import them.
func join(items []Download, queues map[string]*tracked, read map[string]bool) []Download {
	out := []Download{}
	seen := map[string]bool{}
	for _, it := range items {
		key := strings.ToLower(it.ID)
		if t := queues[key]; t != nil {
			m := t.media
			it.Media, seen[key] = &m, true
		}
		if it.Client == Sab && (it.State == Done || it.State == Failed) && it.Media == nil {
			continue
		}
		out = append(out, it)
	}
	for key, t := range queues {
		if !seen[key] && !read[t.item.Client] {
			it := t.item
			m := t.media
			it.Media = &m
			out = append(out, it)
		}
	}
	slices.SortStableFunc(out, func(a, b Download) int {
		return cmp.Or(cmp.Compare(rank(a.State), rank(b.State)), cmp.Compare(b.Added, a.Added))
	})
	return out
}

func rank(state string) int {
	return slices.Index([]string{Processing, Downloading, Checking, Stalled, Queued, Paused, Failed, Seeding, Done}, state)
}
