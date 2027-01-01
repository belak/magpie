-- name: DismissUpgrade :exec
INSERT INTO dismissed_upgrades (item_id, season)
VALUES (?, ?)
ON CONFLICT DO NOTHING;

-- name: RestoreUpgrade :exec
DELETE FROM dismissed_upgrades WHERE item_id = ? AND season = ?;

-- name: ListDismissedUpgrades :many
SELECT d.item_id, d.season, i.collection_id
FROM dismissed_upgrades d JOIN items i ON i.id = d.item_id;
