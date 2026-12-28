-- name: DismissUpgrade :exec
INSERT INTO dismissed_upgrades (household_id, item_id, season)
VALUES (?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: RestoreUpgrade :exec
DELETE FROM dismissed_upgrades
WHERE household_id = ? AND item_id = ? AND season = ?;

-- name: ListDismissedUpgrades :many
SELECT * FROM dismissed_upgrades WHERE household_id = ?;

-- name: MoveDismissedUpgrades :exec
UPDATE OR IGNORE dismissed_upgrades SET household_id = sqlc.arg(to_id)
WHERE household_id = sqlc.arg(from_id);

-- name: DeleteDismissedUpgrades :exec
DELETE FROM dismissed_upgrades WHERE household_id = ?;
