-- name: AddExternalID :exec
INSERT INTO item_external_ids (item_id, collection_id, provider, external_id)
VALUES (?, ?, ?, ?)
ON CONFLICT (collection_id, provider, external_id) DO NOTHING;

-- name: DeleteExternalIDs :exec
DELETE FROM item_external_ids WHERE item_id = ? AND provider = ?;

-- name: ItemByExternalID :one
SELECT items.* FROM items
JOIN item_external_ids e ON e.item_id = items.id
WHERE e.collection_id = ? AND e.provider = ? AND e.external_id = ?;

-- name: ExternalIDsByItem :many
SELECT provider, external_id FROM item_external_ids
WHERE item_id = ?
ORDER BY provider, external_id;

-- name: ItemIDsByExternalIDs :many
SELECT external_id, item_id FROM item_external_ids
WHERE collection_id = ? AND provider = ? AND external_id IN (sqlc.slice('external_ids'));
