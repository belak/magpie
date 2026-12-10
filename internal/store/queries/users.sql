-- name: GetUserBySubject :one
SELECT * FROM users WHERE subject = ?;

-- name: CreateUser :one
INSERT INTO users (subject, email, name) VALUES (?, ?, ?) RETURNING *;

-- name: UpdateUserProfile :one
UPDATE users SET email = ?, name = ? WHERE id = ? RETURNING *;

-- name: SetUserHousehold :exec
UPDATE users SET household_id = ? WHERE id = ?;
