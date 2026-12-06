// Package sysstat reads the whole machine's CPU and memory use: the host
// dockarr runs on (on Linux, read from /proc, which a container shares with
// its host; on macOS, the Mac itself).
package sysstat

import (
	"context"
	"sync"
)

// Sample is the machine's CPU and memory use.
type Sample struct {
	CPU      float64 `json:"cpu" doc:"Percent of all cores, 0-100"`
	Cores    int     `json:"cores"`
	MemUsed  uint64  `json:"memUsed" doc:"Bytes in use, excluding caches"`
	MemTotal uint64  `json:"memTotal"`
}

// Sampler measures CPU use between calls, so each call reports the use
// since the one before.
type Sampler struct {
	mu        sync.Mutex
	busy, all uint64 // CPU time counters at the last call (Linux)
}

// Sample reads the machine's current use.
func (s *Sampler) Sample(ctx context.Context) (Sample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sample(ctx)
}

func percent(part, whole float64) float64 {
	if whole <= 0 {
		return 0
	}
	return min(100, max(0, part/whole*100))
}
