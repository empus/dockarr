package sysstat

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// sample reads /proc/stat and /proc/meminfo. CPU use is measured since the
// last call; the first call measures over a quarter of a second.
func (s *Sampler) sample(ctx context.Context) (Sample, error) {
	busy, all, err := cpuTimes()
	if err != nil {
		return Sample{}, err
	}
	if s.all == 0 {
		s.busy, s.all = busy, all
		select {
		case <-ctx.Done():
			return Sample{}, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
		if busy, all, err = cpuTimes(); err != nil {
			return Sample{}, err
		}
	}
	out := Sample{Cores: runtime.NumCPU()}
	if all > s.all {
		out.CPU = percent(float64(busy-s.busy), float64(all-s.all))
	}
	s.busy, s.all = busy, all
	mem, err := meminfo()
	if err != nil {
		return out, err
	}
	out.MemTotal = mem["MemTotal"]
	out.MemUsed = out.MemTotal - min(out.MemTotal, mem["MemAvailable"])
	return out, nil
}

// cpuTimes returns the busy and total CPU time across all cores.
func cpuTimes() (busy, all uint64, err error) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, fmt.Errorf("read CPU use: %w", err)
	}
	line, _, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(line) // cpu user nice system idle iowait irq softirq steal …
	if len(f) < 5 || f[0] != "cpu" {
		return 0, 0, fmt.Errorf("read CPU use: unexpected %q", line)
	}
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		if i == 8 { // guest time is already counted in user time
			break
		}
		all += n
		if i != 3 && i != 4 { // idle, iowait
			busy += n
		}
	}
	return busy, all, nil
}

// meminfo returns /proc/meminfo's values in bytes.
func meminfo() (map[string]uint64, error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return nil, fmt.Errorf("read memory use: %w", err)
	}
	defer f.Close()
	out := map[string]uint64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		n, _ := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
		out[k] = n * 1024
	}
	return out, sc.Err()
}
