-- name: ChatBots :many
SELECT id, name, enabled, config, secrets, updated_at FROM chat_bots ORDER BY name;

-- Returns no row when the name is taken (names are case-insensitive).
-- name: CreateChatBot :one
INSERT INTO chat_bots (name, enabled, config, secrets) VALUES (?, ?, ?, ?)
ON CONFLICT (name) DO NOTHING
RETURNING id;

-- name: UpdateChatBot :execrows
UPDATE chat_bots SET name = ?, enabled = ?, config = ?, secrets = ?, updated_at = unixepoch() WHERE id = ?;

-- name: DeleteChatBot :execrows
DELETE FROM chat_bots WHERE id = ?;

-- name: ChatUsers :many
SELECT id, bot_id, handle, data FROM chat_users WHERE bot_id = ? ORDER BY handle;

-- Returns no row when the bot already has that handle.
-- name: CreateChatUser :one
INSERT INTO chat_users (bot_id, handle, data) VALUES (?, ?, ?)
ON CONFLICT (bot_id, handle) DO NOTHING
RETURNING id;

-- name: UpdateChatUser :execrows
UPDATE chat_users SET handle = ?, data = ? WHERE id = ? AND bot_id = ?;

-- name: DeleteChatUser :execrows
DELETE FROM chat_users WHERE id = ? AND bot_id = ?;

-- name: AddChatAudit :exec
INSERT INTO chat_audit (bot_id, at, who, command, result) VALUES (?, ?, ?, ?, ?);

-- name: TrimChatAudit :exec
DELETE FROM chat_audit WHERE chat_audit.bot_id = sqlc.arg(bot) AND chat_audit.id <= (
    SELECT a.id FROM chat_audit a WHERE a.bot_id = sqlc.arg(bot) ORDER BY a.id DESC LIMIT 1 OFFSET sqlc.arg(keep)
);

-- name: ChatAudit :many
SELECT id, bot_id, at, who, command, result FROM chat_audit WHERE bot_id = ? ORDER BY id DESC LIMIT ?;
