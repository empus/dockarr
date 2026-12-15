package docker

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// Stats is one resource sample for a running container.
type Stats struct {
	ID       string  `json:"id"`
	CPU      float64 `json:"cpu" doc:"Percent of all of the Docker host's cores, 0-100"`
	MemUsed  uint64  `json:"memUsed" doc:"Bytes, excluding page cache"`
	MemLimit uint64  `json:"memLimit"`
	NetRx    uint64  `json:"netRx" doc:"Total bytes received"`
	NetTx    uint64  `json:"netTx" doc:"Total bytes sent"`
}

type cpuSample struct{ total, system uint64 }

// Collector samples stats for all running containers on an interval and
// fans the latest snapshot out to subscribers.
type Collector struct {
	docker   *Client
	interval time.Duration
	keep     func(Container) bool

	mu      sync.Mutex
	prev    map[string]cpuSample
	latest  []Stats
	subs    map[chan []Stats]struct{}
	lastErr string
}

// NewCollector creates a collector sampling, every interval, the running
// containers keep accepts.
func NewCollector(d *Client, interval time.Duration, keep func(Container) bool) *Collector {
	return &Collector{docker: d, interval: interval, keep: keep, prev: map[string]cpuSample{}, subs: map[chan []Stats]struct{}{}}
}

// Run samples until ctx is cancelled.
func (c *Collector) Run(ctx context.Context) {
	t := time.NewTicker(c.interval)
	defer t.Stop()
	for {
		c.sample(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Snapshot returns the most recent sample set.
func (c *Collector) Snapshot() []Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.latest
}

// Subscribe returns a channel receiving each new snapshot and a cancel func.
func (c *Collector) Subscribe() (<-chan []Stats, func()) {
	ch := make(chan []Stats, 1)
	c.mu.Lock()
	c.subs[ch] = struct{}{}
	c.mu.Unlock()
	return ch, func() {
		c.mu.Lock()
		delete(c.subs, ch)
		c.mu.Unlock()
	}
}

func (c *Collector) sample(ctx context.Context) {
	list, err := c.docker.List(ctx)
	if err != nil {
		c.logErr(err)
		return
	}
	c.logErr(nil)

	var wg sync.WaitGroup
	results := make(chan container.StatsResponse, len(list))
	for _, ct := range list {
		if ct.State != "running" || !c.keep(ct) {
			continue
		}
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			if s, err := c.one(ctx, id); err == nil {
				results <- s
			}
		}(ct.ID)
	}
	wg.Wait()
	close(results)

	c.mu.Lock()
	defer c.mu.Unlock()
	next := make([]Stats, 0, len(list))
	prev := map[string]cpuSample{}
	for r := range results {
		cur := cpuSample{r.CPUStats.CPUUsage.TotalUsage, r.CPUStats.SystemUsage}
		s := Stats{ID: r.ID, MemUsed: memUsed(r.MemoryStats), MemLimit: r.MemoryStats.Limit}
		if p, ok := c.prev[r.ID]; ok && cur.system > p.system && cur.total >= p.total {
			// A share of the whole host (system usage counts every core),
			// so the containers' sum stays within 100%.
			s.CPU = float64(cur.total-p.total) / float64(cur.system-p.system) * 100
		}
		for _, n := range r.Networks {
			s.NetRx += n.RxBytes
			s.NetTx += n.TxBytes
		}
		prev[r.ID] = cur
		next = append(next, s)
	}
	c.prev, c.latest = prev, next
	for ch := range c.subs {
		select { // drop the stale value so slow readers always get the newest
		case <-ch:
		default:
		}
		ch <- next
	}
}

func (c *Collector) one(ctx context.Context, id string) (container.StatsResponse, error) {
	var s container.StatsResponse
	res, err := c.docker.api.ContainerStats(ctx, id, client.ContainerStatsOptions{})
	if err != nil {
		return s, err
	}
	defer res.Body.Close()
	err = json.NewDecoder(res.Body).Decode(&s)
	s.ID = id
	return s, err
}

// logErr logs Docker connectivity changes once instead of every tick.
func (c *Collector) logErr(err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if msg == c.lastErr {
		return
	}
	c.lastErr = msg
	if err != nil {
		slog.Warn("stats collector: docker unavailable", "err", err)
	} else {
		slog.Info("stats collector: docker connected")
	}
}

// memUsed mirrors `docker stats`: usage minus inactive page cache.
func memUsed(m container.MemoryStats) uint64 {
	if v, ok := m.Stats["inactive_file"]; ok && v < m.Usage {
		return m.Usage - v
	}
	return m.Usage
}
