-- name: AddImportLine :execrows
INSERT INTO import_lines (household_id, kind, year, artist, title, dedup_key, format, ripped)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (household_id, kind, dedup_key) DO NOTHING;

-- name: GetImportLine :one
SELECT * FROM import_lines WHERE id = ? AND household_id = ?;

-- name: ListImportLines :many
SELECT * FROM import_lines WHERE household_id = ? ORDER BY id;

-- name: ListProposedImportIDs :many
SELECT id FROM import_lines
WHERE household_id = ? AND state = 'proposed' AND id IN (sqlc.slice('ids'))
ORDER BY id;

-- name: NextDueImportLine :one
SELECT * FROM import_lines
WHERE kind = ? AND state = 'pending' AND due_at <= ?
ORDER BY due_at, id
LIMIT 1;

-- name: UpdateImportLine :execrows
UPDATE import_lines
SET state = ?, reason = ?, match_provider = ?, match_id = ?, match_values = ?,
  attempts = ?, due_at = ?, item_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND household_id = ? AND state = sqlc.arg(previous_state);

-- name: DeleteImportLinesInStates :execrows
DELETE FROM import_lines WHERE household_id = ? AND state IN (sqlc.slice('states'));

-- name: DeleteImportLines :execrows
DELETE FROM import_lines WHERE household_id = ?;

-- name: MoveImportLines :exec
UPDATE OR IGNORE import_lines SET household_id = sqlc.arg(to_id)
WHERE household_id = sqlc.arg(from_id);
