// Package progress keeps long steps from looking stuck.
package progress

import (
	"fmt"
	"io"
	"sync"
	"time"
)

// Every is how often a long step says it's still going.
var Every = 10 * time.Second

// Still writes status() to w every Every until stop is called, so a long
// step doesn't look stuck. status returns "" to skip a line.
func Still(w io.Writer, status func(elapsed time.Duration) string) (stop func()) {
	start, done := time.Now(), make(chan struct{})
	go func() {
		t := time.NewTicker(Every)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if line := status(time.Since(start).Round(time.Second)); line != "" {
					fmt.Fprintln(w, line)
				}
			}
		}
	}()
	return sync.OnceFunc(func() { close(done) })
}
