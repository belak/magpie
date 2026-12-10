-- name: CreateItem :one
INSERT INTO items (kind, title, sort_title, year, notes, details)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetItem :one
SELECT * FROM items WHERE id = ?;

-- name: UpdateItem :one
UPDATE items
SET title = ?, sort_title = ?, year = ?, notes = ?, details = ?,
  updated_at = CURRENT_TIMESTAMP
WHERE id = ?
RETURNING *;

-- name: DeleteItem :execrows
DELETE FROM items WHERE id = ?;

-- name: ListItemsByIDs :many
SELECT * FROM items WHERE id IN (sqlc.slice('ids'));
