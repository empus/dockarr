-- name: CountUsers :one
SELECT COUNT(*) FROM users;

-- Inserts only when no user exists; returns no row otherwise.
-- name: CreateFirstAdmin :one
INSERT INTO users (username, password_hash, role)
SELECT CAST(sqlc.arg(username) AS TEXT), CAST(sqlc.arg(password_hash) AS TEXT), 'admin'
WHERE NOT EXISTS (SELECT 1 FROM users)
RETURNING id;

-- name: UserByUsername :one
SELECT id, username, password_hash, role FROM users WHERE username = ?;

-- name: UserByID :one
SELECT id, username, password_hash, role FROM users WHERE id = ?;

-- name: SetPassword :execrows
UPDATE users SET password_hash = ? WHERE id = ?;

-- name: Users :many
SELECT id, username, password_hash, role FROM users ORDER BY username;

-- Returns no row when the name is taken (names are case-insensitive).
-- name: CreateUser :one
INSERT INTO users (username, password_hash, role) VALUES (?, ?, ?)
ON CONFLICT (username) DO NOTHING
RETURNING id;

-- Changes nothing when it would leave no admin.
-- name: SetRole :execrows
UPDATE users SET role = sqlc.arg(role)
WHERE users.id = sqlc.arg(id)
  AND (role <> 'admin' OR sqlc.arg(role) = 'admin'
       OR (SELECT COUNT(*) FROM users a WHERE a.role = 'admin') > 1);

-- Deletes nothing when it would leave no admin. Sessions and passkeys go
-- with the user (ON DELETE CASCADE).
-- name: DeleteUser :execrows
DELETE FROM users
WHERE users.id = ?
  AND (role <> 'admin' OR (SELECT COUNT(*) FROM users a WHERE a.role = 'admin') > 1);
