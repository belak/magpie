-- name: CreateItem :one
INSERT INTO items (collection_id, kind, title, sort_title, year, notes, details)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetItem :one
SELECT * FROM items WHERE id = ?;

-- name: UpdateItem :one
UPDATE items
SET title = ?, sort_title = ?, year = ?, notes = ?, details = ?,
  updated_at = CURRENT_TIMESTAMP
WHERE id = ?
RETURNING *;

-- name: MoveItem :execrows
UPDATE items SET collection_id = ? WHERE id = ?;

-- name: DeleteItem :execrows
DELETE FROM items WHERE id = ?;

-- name: ListItemsByIDs :many
SELECT * FROM items WHERE id IN (sqlc.slice('ids'));
