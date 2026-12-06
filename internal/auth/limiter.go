package auth

import (
	"sync"
	"time"
)

// Limiter throttles failed logins per key (client IP) with a fixed window.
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

// NewLimiter allows max failures per window for each key.
func NewLimiter(max int, per time.Duration) *Limiter {
	return &Limiter{max: max, window: per, hits: map[string]window{}}
}

// Allowed reports whether key may attempt another login.
func (l *Limiter) Allowed(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.hits[key]
	return !ok || time.Since(w.start) > l.window || w.count < l.max
}

// Fail records a failed attempt for key.
func (l *Limiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.hits[key]
	if time.Since(w.start) > l.window {
		w = window{start: time.Now()}
	}
	w.count++
	l.hits[key] = w
}

// Reset clears key after a successful login.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}
