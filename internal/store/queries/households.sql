-- name: CreateHousehold :one
INSERT INTO households (name) VALUES (?) RETURNING *;

-- name: ListHouseholds :many
SELECT * FROM households ORDER BY name;

-- name: GetHousehold :one
SELECT * FROM households WHERE id = ?;

-- name: RenameHousehold :execrows
UPDATE households SET name = ? WHERE id = ?;

-- name: DeleteHousehold :execrows
DELETE FROM households WHERE id = ?;
