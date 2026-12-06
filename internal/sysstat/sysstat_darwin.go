package sysstat

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// sample asks macOS: CPU use is the sum of every process's recent use (as
// ps reports it, per core) over the cores; memory in use is active, wired
// and compressed pages, as Activity Monitor counts it.
func (s *Sampler) sample(ctx context.Context) (Sample, error) {
	out := Sample{Cores: runtime.NumCPU()}
	ps, err := exec.CommandContext(ctx, "ps", "-A", "-o", "%cpu=").Output()
	if err != nil {
		return out, fmt.Errorf("read CPU use: %w", err)
	}
	var sum float64
	for _, f := range strings.Fields(string(ps)) {
		n, _ := strconv.ParseFloat(strings.ReplaceAll(f, ",", "."), 64)
		sum += n
	}
	out.CPU = percent(sum, float64(100*out.Cores))

	total, err := exec.CommandContext(ctx, "sysctl", "-n", "hw.memsize").Output()
	if err != nil {
		return out, fmt.Errorf("read memory size: %w", err)
	}
	out.MemTotal, _ = strconv.ParseUint(strings.TrimSpace(string(total)), 10, 64)
	vm, err := exec.CommandContext(ctx, "vm_stat").Output()
	if err != nil {
		return out, fmt.Errorf("read memory use: %w", err)
	}
	out.MemUsed = min(out.MemTotal, vmUsed(string(vm)))
	return out, nil
}

var (
	pageSize = regexp.MustCompile(`page size of (\d+) bytes`)
	vmLine   = regexp.MustCompile(`(?m)^(Pages [^:]+|"Translation faults"):\s+(\d+)\.`)
)

// vmUsed is the bytes in use from vm_stat's output.
func vmUsed(out string) uint64 {
	size := uint64(4096)
	if m := pageSize.FindStringSubmatch(out); m != nil {
		size, _ = strconv.ParseUint(m[1], 10, 64)
	}
	pages := map[string]uint64{}
	for _, m := range vmLine.FindAllStringSubmatch(out, -1) {
		pages[m[1]], _ = strconv.ParseUint(m[2], 10, 64)
	}
	return (pages["Pages active"] + pages["Pages wired down"] + pages["Pages occupied by compressor"]) * size
}
