-- name: UpsertUser :one
INSERT INTO users (subject, email, name) VALUES (?, ?, ?)
ON CONFLICT (subject) DO UPDATE SET email = excluded.email, name = excluded.name
RETURNING *;

-- name: ListUsers :many
SELECT * FROM users ORDER BY id;

-- name: SetUserHousehold :execrows
UPDATE users SET household_id = ? WHERE id = ?;
