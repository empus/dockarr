package wiring

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/stack"
)

// An app can keep running but stop answering: hung on a database lock, out
// of threads, stuck on a mount. Docker sees it running, and only gluetun and
// Recyclarr have health checks, so the self-heal job asks each web app
// itself, every 5 minutes, and restarts one that stopped answering.

const (
	answerEvery   = 5 * time.Minute
	answerTimeout = 15 * time.Second
	silentAfter   = 3             // checks in a row without an answer: 15 minutes
	restartEvery  = 6 * time.Hour // at most one restart per app in this time
)

// WatchAnswers asks every running web app for its page. One that answered
// before and then doesn't for 15 minutes is restarted, at most every 6
// hours, and reported if that doesn't help. Apps dockarr never got an
// answer from (it can't reach them, say) are left alone.
func (w *Wirer) WatchAnswers(ctx context.Context, note func(app, msg string, ok bool)) {
	if !w.healed.due("answers", answerEvery) {
		return
	}
	r, err := w.start(ctx, nil)
	if err != nil {
		return
	}
	for i := range r.Stack.Catalog().Services {
		mf := &r.Stack.Catalog().Services[i]
		if mf.WebPort == 0 || !r.enabled(mf.ID) || !r.running(ctx, mf.ID) || !r.netUp(ctx, stack.NetworkOf(mf, r.cfg)) {
			continue
		}
		actx, cancel := context.WithTimeout(ctx, answerTimeout)
		err := r.answers(actx, mf.ID)
		cancel()
		r.silent(ctx, mf.ID, err, note)
	}
}

// netUp reports whether the service an app shares its network with (the
// VPN, say) is running and healthy. While it isn't, the app can't answer and
// restarting it wouldn't help: the VPN check reports and repairs the tunnel.
func (r *run) netUp(ctx context.Context, id string) bool {
	if id == "" {
		return true
	}
	out, err := r.Docker.Run(ctx, nil, "inspect", "-f", "{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}", r.Stack.Container(id))
	f := strings.Fields(out)
	return err == nil && len(f) > 0 && f[0] == "running" && (len(f) == 1 || f[1] == "healthy")
}

// silent counts an app's checks without an answer and acts on them.
func (r *run) silent(ctx context.Context, id string, err error, note func(string, string, bool)) {
	h := &r.healed
	h.mu.Lock()
	if h.answered == nil {
		h.answered, h.unanswered = map[string]bool{}, map[string]int{}
	}
	if err == nil {
		was := h.unanswered[id]
		h.answered[id], h.unanswered[id] = true, 0
		h.mu.Unlock()
		if was >= silentAfter {
			note(r.name(id), "Answering again.", true)
		}
		return
	}
	if !h.answered[id] {
		h.mu.Unlock()
		return
	}
	h.unanswered[id]++
	n := h.unanswered[id]
	h.mu.Unlock()
	if n < silentAfter {
		return
	}
	name := r.name(id)
	if !h.due(id+"/restart", restartEvery) {
		if n == silentAfter {
			note(name, fmt.Sprintf("Running, but not answering (%s), even after dockarr restarted it within the last %s. Its logs on its app page say why.", reason(err), restartEvery), false)
		}
		return
	}
	if _, rerr := r.Docker.Run(ctx, nil, "restart", r.Stack.Container(id)); rerr != nil {
		note(name, fmt.Sprintf("Running, but not answering for 15 minutes (%s), and restarting it failed: %v. Restart it on its app page.", reason(err), rerr), false)
		return
	}
	h.mu.Lock()
	h.unanswered[id] = 0
	h.mu.Unlock()
	note(name, fmt.Sprintf("Was running but hadn't answered for 15 minutes (%s), so dockarr restarted it.", reason(err)), true)
}
