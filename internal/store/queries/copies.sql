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
SET format = ?, notes = ?, details = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND household_id = ?
RETURNING *;

-- name: DeleteCopy :execrows
DELETE FROM copies WHERE id = ? AND household_id = ?;

-- name: TransferCopy :execrows
UPDATE copies SET household_id = ? WHERE id = ?;

-- name: ListCopiesForItems :many
SELECT * FROM copies WHERE item_id IN (sqlc.slice('item_ids')) ORDER BY id;

-- name: MoveCopies :exec
UPDATE copies SET household_id = sqlc.arg(to_id) WHERE household_id = sqlc.arg(from_id);

-- name: LastFormat :one
-- The format of the newest copy or wish a household has of a kind, which is
-- blank when it doesn't name one.
SELECT CAST(format AS TEXT) AS format FROM (
  SELECT coalesce(c.format, '') AS format, c.created_at, 1 AS is_copy, c.id
  FROM copies c JOIN items i ON i.id = c.item_id
  WHERE c.household_id = sqlc.arg(household_id) AND i.kind = sqlc.arg(kind)
  UNION ALL
  SELECT w.format, w.created_at, 0 AS is_copy, w.id
  FROM wants w JOIN items i ON i.id = w.item_id
  WHERE w.household_id = sqlc.arg(household_id) AND i.kind = sqlc.arg(kind)
)
ORDER BY created_at DESC, is_copy DESC, id DESC
LIMIT 1;
