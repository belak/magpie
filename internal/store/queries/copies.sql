-- name: CreateCopy :one
INSERT INTO copies (item_id, household_id, format, notes, details)
VALUES (?, ?, ?, ?, ?)
RETURNING *;

-- name: GetCopy :one
SELECT * FROM copies WHERE id = ?;

-- name: ListCopiesForItem :many
SELECT * FROM copies WHERE item_id = ? ORDER BY id;

-- name: UpdateCopy :one
UPDATE copies
SET household_id = ?, format = ?, notes = ?, details = ?,
  updated_at = CURRENT_TIMESTAMP
WHERE id = ?
RETURNING *;

-- name: DeleteCopy :execrows
DELETE FROM copies WHERE id = ?;

-- name: ListCopiesForItems :many
SELECT * FROM copies WHERE item_id IN (sqlc.slice('item_ids')) ORDER BY id;
