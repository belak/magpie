-- name: CreateCollection :one
INSERT INTO collections (name, kind) VALUES (?, ?) RETURNING *;

-- name: GetCollection :one
SELECT * FROM collections WHERE id = ?;

-- name: ListCollections :many
SELECT * FROM collections ORDER BY name, id;

-- name: ListCollectionsOf :many
SELECT sqlc.embed(collections), m.role FROM collections
JOIN collection_members m ON m.collection_id = collections.id
WHERE m.user_id = ?
ORDER BY collections.name, collections.id;

-- name: UpdateCollection :exec
UPDATE collections SET name = ?, kind = ? WHERE id = ?;

-- name: DeleteCollection :exec
DELETE FROM collections WHERE id = ?;

-- name: CollectionHasItems :one
SELECT CAST(EXISTS (SELECT 1 FROM items WHERE collection_id = ?) AS BOOLEAN);

-- name: SetMember :exec
INSERT INTO collection_members (collection_id, user_id, role) VALUES (?, ?, ?)
ON CONFLICT (collection_id, user_id) DO UPDATE SET role = excluded.role;

-- name: RemoveMember :execrows
DELETE FROM collection_members WHERE collection_id = ? AND user_id = ?;

-- name: ListMembers :many
SELECT sqlc.embed(users), m.role FROM users
JOIN collection_members m ON m.user_id = users.id
WHERE m.collection_id = ?
ORDER BY users.id;
