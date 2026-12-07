package heal

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/notify"
)

// alert decides what to send for an event: a problem once, until something
// of the same app works again; then that it's over; and otherwise a new
// repair (sent only when the user asked for repairs). Call with mu held.
func (j *Job) alert(app, msg string, ok, fresh bool) (notify.Kind, bool) {
	if j.told == nil {
		j.told = map[string]bool{}
	}
	key := app + "\x00" + msg
	if !ok {
		if j.told[key] {
			return 0, false
		}
		j.told[key] = true
		return notify.Problem, true
	}
	over := false
	for k := range j.told {
		if strings.HasPrefix(k, app+"\x00") {
			delete(j.told, k)
			over = true
		}
	}
	if over {
		return notify.Fixed, true
	}
	return notify.Repair, fresh
}

// send delivers an alert in the background; a failure is only logged, as
// the event is on the Overview anyway.
func (j *Job) send(m notify.Message) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := j.notify(ctx, m); err != nil {
		slog.Warn("notification not sent", "app", m.Title, "err", err)
	}
}
