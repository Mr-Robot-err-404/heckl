-- name: AddRepo :one
INSERT INTO repos (owner, name, added_at)
VALUES (?, ?, ?)
ON CONFLICT(owner, name) DO UPDATE SET added_at = excluded.added_at
RETURNING *;

-- name: ListRepos :many
SELECT * FROM repos ORDER BY added_at DESC;

-- name: DeleteRepo :exec
DELETE FROM repos WHERE owner = ? AND name = ?;

-- name: ListOrgs :many
SELECT DISTINCT owner FROM repos ORDER BY owner ASC;

-- name: ListReposByOwner :many
SELECT * FROM repos WHERE owner = ? ORDER BY name ASC;

-- name: GetRepoSetup :one
SELECT setup_bash, setup_notes, squire_status, squire_error, squire_request FROM repos WHERE owner = ? AND name = ?;

-- name: SaveRepoSetup :execrows
UPDATE repos SET setup_bash = ?, setup_notes = ? WHERE owner = ? AND name = ?;

-- name: SetSquireStatus :execrows
UPDATE repos SET squire_status = ?, squire_error = ?, squire_request = ? WHERE owner = ? AND name = ?;

-- name: InterruptSquires :exec
UPDATE repos SET squire_status = 'error', squire_error = 'Heckl restarted before Squire finished. Submit the request again.' WHERE squire_status = 'running';
