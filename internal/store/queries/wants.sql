-- name: CreateWant :one
INSERT INTO wants (item_id, household_id, format, note, details)
VALUES (?, ?, ?, ?, ?)
RETURNING *;

-- name: GetWant :one
SELECT * FROM wants WHERE id = ?;

-- name: UpdateWant :one
UPDATE wants SET format = ?, note = ?, details = ?
WHERE id = ? AND household_id = ?
RETURNING *;

-- name: DeleteWant :execrows
DELETE FROM wants WHERE id = ? AND household_id = ?;

-- name: ListWantsForItem :many
SELECT * FROM wants WHERE item_id = ? ORDER BY id;

-- name: ListWantsForItems :many
SELECT * FROM wants WHERE item_id IN (sqlc.slice('item_ids')) ORDER BY id;

-- name: TransferWant :execrows
UPDATE wants SET household_id = ? WHERE id = ?;

-- name: MoveWants :exec
UPDATE wants SET household_id = sqlc.arg(to_id) WHERE household_id = sqlc.arg(from_id);
