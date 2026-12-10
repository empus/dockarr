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
