-- name: CreatePasskey :exec
INSERT INTO passkeys (id, user_id, name, credential) VALUES (?, ?, ?, ?);

-- name: PasskeysByUser :many
SELECT id, user_id, name, credential, created_at, last_used_at
FROM passkeys WHERE user_id = ? ORDER BY created_at, rowid;

-- name: TouchPasskey :exec
UPDATE passkeys SET credential = ?, last_used_at = ? WHERE id = ?;

-- name: DeletePasskey :execrows
DELETE FROM passkeys WHERE id = ? AND user_id = ?;
