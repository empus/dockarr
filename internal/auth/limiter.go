package auth

import (
	"sync"
	"time"
)

// Limiter throttles logins per key (client IP) with a fixed window.
type Limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string]window
}

type window struct {
	count int
	start time.Time
}

// NewLimiter allows max attempts per window for each key, until one succeeds.
func NewLimiter(max int, per time.Duration) *Limiter {
	return &Limiter{max: max, window: per, hits: map[string]window{}}
}

// Attempt counts a login attempt for key and reports whether it may go ahead.
// Counting before the attempt means parallel guesses can't all slip through.
// Call Reset after a successful login.
func (l *Limiter) Attempt(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.hits) > 1024 { // drop expired windows so the map can't grow forever
		for k, w := range l.hits {
			if now.Sub(w.start) > l.window {
				delete(l.hits, k)
			}
		}
	}
	w := l.hits[key]
	if now.Sub(w.start) > l.window {
		w = window{start: now}
	}
	if w.count >= l.max {
		return false
	}
	w.count++
	l.hits[key] = w
	return true
}

// Reset clears key after a successful login.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}
