package irc

import (
	"sync"
	"time"
)

// Priority orders the output queue.
type Priority int

const (
	// Control lines (PONG, JOIN, NICK, MODE, CAP) skip the token bucket, so
	// a backlog of replies can never cause a ping timeout.
	Control Priority = iota
	// Reply is an answer to a command.
	Reply
	// Alert is a notification nobody asked for; dropped first.
	Alert
)

// Flood is the token bucket that paces output: the bucket holds Burst
// tokens, one comes back every Every, and each line costs one plus one per
// 240 bytes. With the defaults that's ircu's limit (2 seconds a line plus 1
// per 120 bytes, up to 10 seconds ahead), which is stricter than other
// common ircds'; a faster Every shortens both.
type Flood struct {
	Burst float64       `json:"burst"`
	Every time.Duration `json:"every"`
}

// DefaultFlood is about one line every 2 seconds, with bursts of 5.
var DefaultFlood = Flood{Burst: 5, Every: 2 * time.Second}

const (
	replyQueue = 200 // lines waiting per priority before the oldest are dropped
	alertQueue = 40
)

type queued struct {
	line   string
	target string // for counting dropped alerts
}

// queue is the output queue: one FIFO per priority and the token bucket.
type queue struct {
	mu      sync.Mutex
	lines   [3][]queued
	dropped map[string]int // alert target → alerts dropped while backed up
	tokens  float64
	last    time.Time
	flood   Flood
	wake    chan struct{}
	now     func() time.Time
}

func newQueue(f Flood) *queue {
	return &queue{flood: f, tokens: f.Burst, last: time.Now(), wake: make(chan struct{}, 1), dropped: map[string]int{}, now: time.Now}
}

func (q *queue) setFlood(f Flood) {
	q.mu.Lock()
	q.flood = f
	q.tokens = min(q.tokens, f.Burst)
	q.mu.Unlock()
}

// push adds a line. Over a queue's limit its oldest line is dropped; a
// dropped alert is counted so the target hears how many it missed.
func (q *queue) push(p Priority, target, line string) {
	q.mu.Lock()
	limit := replyQueue
	if p == Alert {
		limit = alertQueue
	}
	if p != Control && len(q.lines[p]) >= limit {
		if p == Alert {
			q.dropped[q.lines[p][0].target]++
		}
		q.lines[p] = q.lines[p][1:]
	}
	q.lines[p] = append(q.lines[p], queued{line, target})
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// depth is how many lines are waiting.
func (q *queue) depth() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.lines[0]) + len(q.lines[1]) + len(q.lines[2])
}

// clear empties the queue, for a new connection.
func (q *queue) clear() {
	q.mu.Lock()
	q.lines = [3][]queued{}
	q.dropped = map[string]int{}
	q.tokens, q.last = q.flood.Burst, q.now()
	q.mu.Unlock()
}

func cost(line string) float64 { return 1 + float64(len(line))/240 }

// next returns the line to send now, or how long to wait before asking
// again (0 when nothing is waiting).
func (q *queue) next() (string, time.Duration) {
	q.mu.Lock()
	defer q.mu.Unlock()
	now := q.now()
	if q.flood.Every > 0 {
		q.tokens = min(q.flood.Burst, q.tokens+float64(now.Sub(q.last))/float64(q.flood.Every))
	}
	q.last = now
	for p := range q.lines {
		if len(q.lines[p]) == 0 {
			continue
		}
		item := q.lines[p][0]
		if Priority(p) != Control {
			c := cost(item.line)
			// A line costing more than the bucket holds goes when it's full.
			if q.tokens < min(c, q.flood.Burst) {
				need := min(c, q.flood.Burst) - q.tokens
				return "", max(time.Duration(need*float64(q.flood.Every)), 10*time.Millisecond)
			}
			q.tokens -= c
		}
		q.lines[p] = q.lines[p][1:]
		return item.line, 0
	}
	return "", 0
}

// takeDropped returns and resets each target's count of dropped alerts.
func (q *queue) takeDropped() map[string]int {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.dropped) == 0 {
		return nil
	}
	d := q.dropped
	q.dropped = map[string]int{}
	return d
}
