-- name: RecentEvent :one
SELECT id, count FROM events
WHERE app = ? AND kind = ? AND source = ? AND message = ? AND actor = ? AND at >= ?
ORDER BY id DESC LIMIT 1;

-- name: BumpEvent :exec
UPDATE events SET at = ?, count = count + 1, open = ? WHERE id = ?;

-- name: InsertEvent :one
INSERT INTO events (at, app, kind, source, message, actor, open) VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: CloseEvent :execrows
UPDATE events SET open = FALSE WHERE id = ?;

-- name: CloseAppEvents :execrows
UPDATE events SET open = FALSE
WHERE open AND source = sqlc.arg(source) AND (CAST(sqlc.arg(app) AS TEXT) = '' OR app = sqlc.arg(app));

-- Kinds is a comma-separated list wrapped in commas (",problem,warning,"),
-- or empty for any.
-- name: Events :many
SELECT id, at, app, kind, source, message, actor, count, open FROM events
WHERE (CAST(sqlc.arg(kinds) AS TEXT) = '' OR instr(sqlc.arg(kinds), ',' || kind || ',') > 0)
  AND (CAST(sqlc.arg(app) AS TEXT) = '' OR app = sqlc.arg(app))
  AND (CAST(sqlc.arg(source) AS TEXT) = '' OR source = sqlc.arg(source))
  AND (NOT CAST(sqlc.arg(only_open) AS BOOLEAN) OR open)
  AND at < sqlc.arg(before)
ORDER BY at DESC, id DESC
LIMIT sqlc.arg(lim);

-- name: EventsSeen :one
SELECT seen_id FROM event_seen WHERE user_id = ?;

-- name: SetEventsSeen :exec
INSERT INTO event_seen (user_id, seen_id) VALUES (?, ?)
ON CONFLICT (user_id) DO UPDATE SET seen_id = max(seen_id, excluded.seen_id);

-- name: CountEventsAfter :one
SELECT count(*) FROM events WHERE id > ? AND kind = ?;

-- name: LastEventID :one
SELECT CAST(coalesce(max(id), 0) AS INTEGER) FROM events;

-- name: PruneEvents :exec
DELETE FROM events WHERE at < ? AND NOT open;
