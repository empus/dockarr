-- name: PutShareUsage :exec
INSERT INTO share_usage (day, used, total) VALUES (?, ?, ?)
ON CONFLICT (day) DO UPDATE SET used = excluded.used, total = excluded.total;

-- name: ShareUsageSince :many
SELECT day, used, total FROM share_usage WHERE day >= ? ORDER BY day;
