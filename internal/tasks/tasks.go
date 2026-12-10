// Package tasks runs long operations (stack apply, image pulls) in the
// background and keeps their output so the UI can follow along live.
package tasks

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"
)

// Task states.
const (
	Running   = "running"
	Succeeded = "succeeded"
	Failed    = "failed"
)

const (
	keep     = 20     // finished tasks remembered
	maxLines = 20_000 // output lines kept per task
	timeout  = 3 * time.Hour
)

// Info is a snapshot of a task.
type Info struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	State   string     `json:"state" enum:"running,succeeded,failed"`
	Error   string     `json:"error,omitempty"`
	Started time.Time  `json:"started"`
	Ended   *time.Time `json:"ended,omitempty"`
}

type task struct {
	mu      sync.Mutex
	info    Info
	lines   []string
	partial []byte
	changed chan struct{} // closed and replaced on every update
}

// Registry holds recent tasks.
type Registry struct {
	mu    sync.Mutex
	tasks map[string]*task
	order []string
}

// New returns an empty registry.
func New() *Registry { return &Registry{tasks: map[string]*task{}} }

// Start runs fn in the background. Everything it writes to w becomes the
// task's output. It returns the task ID.
func (r *Registry) Start(name string, fn func(ctx context.Context, w io.Writer) error) string {
	b := make([]byte, 8)
	rand.Read(b)
	t := &task{info: Info{ID: hex.EncodeToString(b), Name: name, State: Running, Started: time.Now()}, changed: make(chan struct{})}

	r.mu.Lock()
	r.tasks[t.info.ID] = t
	r.order = append(r.order, t.info.ID)
	if len(r.order) > keep {
		delete(r.tasks, r.order[0])
		r.order = r.order[1:]
	}
	r.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		w := &Writer{t: t}
		err := fn(ctx, w)
		if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = fmt.Errorf("stopped after %s, the longest dockarr lets one task run: %w", timeout, err)
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		if len(t.partial) > 0 {
			t.append(string(t.partial))
		}
		now := time.Now()
		t.info.Ended, t.info.State = &now, Succeeded
		took := now.Sub(t.info.Started).Round(time.Second)
		if err != nil {
			t.info.State, t.info.Error = Failed, err.Error()
			slog.Warn("task failed", "task", name, "took", took, "err", err)
		} else {
			slog.Info("task done", "task", name, "took", took)
		}
		t.notify()
	}()
	return t.info.ID
}

// Get returns a task's current info.
func (r *Registry) Get(id string) (Info, bool) {
	t := r.get(id)
	if t == nil {
		return Info{}, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.info, true
}

// Follow calls line for every output line, from the first, waiting
// for more until the task ends or ctx is cancelled. It returns the final info.
func (r *Registry) Follow(ctx context.Context, id string, line func(string)) (Info, bool) {
	t := r.get(id)
	if t == nil {
		return Info{}, false
	}
	next := 0
	for {
		t.mu.Lock()
		lines, info, changed := t.lines[next:], t.info, t.changed
		next = len(t.lines)
		t.mu.Unlock()
		for _, l := range lines {
			line(l)
		}
		if info.State != Running {
			return info, true
		}
		select {
		case <-ctx.Done():
			return info, true
		case <-changed:
		}
	}
}

func (r *Registry) get(id string) *task {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.tasks[id]
}

// Writer splits output into lines for a task. It is safe for concurrent use.
type Writer struct{ t *task }

func (w *Writer) Write(p []byte) (int, error) {
	t := w.t
	t.mu.Lock()
	defer t.mu.Unlock()
	t.partial = append(t.partial, p...)
	for {
		i := bytes.IndexAny(t.partial, "\r\n")
		if i < 0 {
			break
		}
		if i > 0 {
			t.append(string(t.partial[:i]))
		}
		t.partial = t.partial[i+1:]
	}
	t.notify()
	return len(p), nil
}

func (t *task) append(line string) {
	if len(t.lines) < maxLines {
		t.lines = append(t.lines, line)
	} else if len(t.lines) == maxLines {
		t.lines = append(t.lines, "… output truncated")
	}
}

func (t *task) notify() {
	close(t.changed)
	t.changed = make(chan struct{})
}
