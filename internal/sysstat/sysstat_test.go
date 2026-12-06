package sysstat

import (
	"context"
	"testing"
)

// The machine's use is readable here, and within its bounds.
func TestSample(t *testing.T) {
	var s Sampler
	got, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Cores < 1 || got.MemTotal == 0 || got.MemUsed == 0 || got.MemUsed > got.MemTotal || got.CPU < 0 || got.CPU > 100 {
		t.Errorf("sample = %+v", got)
	}
}
