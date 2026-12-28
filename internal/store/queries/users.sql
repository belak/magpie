-- name: UpsertUser :one
INSERT INTO users (subject, email, name) VALUES (?, ?, ?)
ON CONFLICT (subject) DO UPDATE SET email = excluded.email, name = excluded.name
RETURNING *;

-- name: ListUsers :many
SELECT * FROM users ORDER BY id;

-- name: SetUserHousehold :execrows
UPDATE users SET household_id = ? WHERE id = ?;

-- name: GetUser :one
SELECT * FROM users WHERE id = ?;

-- name: MoveUsers :exec
UPDATE users SET household_id = sqlc.arg(to_id) WHERE household_id = sqlc.arg(from_id);
