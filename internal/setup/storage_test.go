package setup

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/empus/dockarr/internal/store"
)

func TestReadDF(t *testing.T) {
	d, ok := readDF("172.16.4.8:/var/nfs/shared/media 9765625000 950195312 8815429688 10% /data")
	want := Space{Total: 9765625000 * 1024, Used: 950195312 * 1024, Free: 8815429688 * 1024}
	if !ok || d != want {
		t.Fatalf("readDF = %+v, %v", d, ok)
	}
	if _, ok := readDF("Filesystem 1024-blocks Used Available Capacity Mounted on"); ok {
		t.Fatal("read the header line")
	}
	if got := (Space{Used: 85, Free: 15}).Pct(); got != 85 {
		t.Fatalf("Pct = %v", got)
	}
}

func TestForecast(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	days := func(n int, perDay int64) []store.ShareUsage {
		var h []store.ShareUsage
		for i := n; i >= 0; i-- {
			h = append(h, store.ShareUsage{Day: now.Truncate(24*time.Hour).AddDate(0, 0, -i), Used: 1000 - int64(i)*perDay, Total: 2000})
		}
		return h
	}
	if got := forecast(days(10, 10), 1000, now); got == nil || *got != 100 {
		t.Fatalf("growing 10/day with 1000 free = %v, want 100", got)
	}
	if got := forecast(days(5, 10), 1000, now); got != nil {
		t.Fatalf("under a week of history = %d, want none", *got)
	}
	if got := forecast(days(10, 0), 1000, now); got != nil {
		t.Fatalf("flat usage = %d, want none", *got)
	}
	if got := forecast(days(10, -10), 1000, now); got != nil {
		t.Fatalf("shrinking usage = %d, want none", *got)
	}
	if got := forecast(days(10, 1), 1e9, now); got != nil {
		t.Fatalf("decades away = %d, want none", *got)
	}
	// Only the last 30 days count: a burst long ago doesn't.
	old := append([]store.ShareUsage{{Day: now.AddDate(0, 0, -200), Used: 0, Total: 2000}}, days(10, 10)...)
	if got := forecast(old, 1000, now); got == nil || *got != 100 {
		t.Fatalf("with old history = %v, want 100", got)
	}
}

func TestFormatBytes(t *testing.T) {
	for b, want := range map[int64]string{999: "999 B", 1500: "1.5 kB", 973e9: "973.0 GB", 10e12: "10.0 TB"} {
		if got := formatBytes(b); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", b, got, want)
		}
	}
}

// TestWatchStorage reads the share and scratch inside the apps, records the
// share's usage, and alerts once per level, then when it's over.
func TestWatchStorage(t *testing.T) {
	var shareUsed, scratchUsed int64 = 50, 10 // percent
	d := &fakeDocker{other: func(args []string) (string, error) {
		if args[0] != "exec" {
			return "", errors.New("unexpected")
		}
		switch {
		case args[1] == "sonarr" && args[len(args)-1] == "/data":
			return fmt.Sprintf("Filesystem 1024-blocks Used Available Capacity Mounted on\nnas:/media 1000 %d %d 50%% /data\n", shareUsed*10, 1000-shareUsed*10), nil
		case args[1] == qbit && args[len(args)-1] == "/scratch":
			return fmt.Sprintf("/dev/sdb 100 %d %d 10%% /scratch\n", scratchUsed, 100-scratchUsed), nil
		}
		return "", errors.New("no such container")
	}}
	s := newService(t, d)
	ctx := context.Background()
	type ev struct {
		msg string
		ok  bool
	}
	var got []ev
	note := func(app, msg string, ok bool) {
		if app != shareName {
			t.Errorf("app = %q", app)
		}
		got = append(got, ev{msg, ok})
	}
	round := func(pct int64) {
		shareUsed = pct
		s.WatchStorage(ctx, note)
	}

	round(50)
	st, err := s.Storage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Share == nil || st.Share.Used != 500*1024 || st.Scratch == nil || st.Scratch.Free != 90*1024 || st.WarnPct != 85 || st.FullPct != 95 {
		t.Fatalf("Storage = %+v share %+v scratch %+v", st, st.Share, st.Scratch)
	}
	if len(st.History) != 1 || st.History[0].Used != 500*1024 {
		t.Fatalf("History = %+v", st.History)
	}

	for _, pct := range []int64{86, 90, 96, 97, 90, 84.0, 83} {
		round(pct)
	}
	want := []struct {
		prefix string
		ok     bool
	}{{"Over 85% full", false}, {"Over 95% full", false}, {"Below 85% full again", true}}
	if len(got) != len(want) {
		t.Fatalf("notes = %+v", got)
	}
	for i, w := range want {
		if !strings.HasPrefix(got[i].msg, w.prefix) || got[i].ok != w.ok {
			t.Errorf("note %d = %+v, want %q ok=%v", i, got[i], w.prefix, w.ok)
		}
	}
	// Written at most once an hour: still the first reading.
	if st, _ := s.Storage(ctx); st.History[0].Used != 500*1024 {
		t.Fatalf("History rewritten within the hour: %+v", st.History)
	}
}
