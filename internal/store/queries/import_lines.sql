-- name: AddImportLine :execrows
INSERT INTO import_lines (household_id, kind, year, artist, title, dedup_key, format, ripped)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (household_id, kind, dedup_key) DO NOTHING;

-- name: GetImportLine :one
SELECT * FROM import_lines WHERE id = ?;

-- name: ListImportLines :many
SELECT * FROM import_lines ORDER BY id;

-- name: NextDueImportLine :one
SELECT * FROM import_lines
WHERE kind = ? AND state = 'pending' AND due_at <= ?
ORDER BY due_at, id
LIMIT 1;

-- name: UpdateImportLine :exec
UPDATE import_lines
SET state = ?, reason = ?, match_provider = ?, match_id = ?, match_values = ?,
  attempts = ?, due_at = ?, item_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ?;

-- name: DeleteImportLinesInStates :execrows
DELETE FROM import_lines WHERE state IN (sqlc.slice('states'));

-- name: DeleteAllImportLines :execrows
DELETE FROM import_lines;
