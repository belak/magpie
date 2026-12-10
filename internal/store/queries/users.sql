-- name: UpsertUser :one
INSERT INTO users (subject, email, name) VALUES (?, ?, ?)
ON CONFLICT (subject) DO UPDATE SET email = excluded.email, name = excluded.name
RETURNING *;

-- name: SetUserHousehold :exec
UPDATE users SET household_id = ? WHERE id = ?;
