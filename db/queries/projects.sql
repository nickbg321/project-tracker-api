-- "search" is an ILIKE pattern. Null filters match everything. Keep the
-- conditions identical in both queries.

-- name: ListProjects :many
SELECT * FROM projects
WHERE (sqlc.narg('search')::text IS NULL OR name ILIKE sqlc.narg('search') OR description ILIKE sqlc.narg('search'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountProjects :one
SELECT count(*) FROM projects
WHERE (sqlc.narg('search')::text IS NULL OR name ILIKE sqlc.narg('search') OR description ILIKE sqlc.narg('search'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'));

-- name: CreateProject :one
INSERT INTO projects (name, description) VALUES ($1, $2) RETURNING *;

-- name: GetProject :one
SELECT * FROM projects WHERE id = $1;

-- name: GetProjects :many
SELECT * FROM projects WHERE id = ANY(sqlc.arg('ids')::uuid[]);

-- name: UpdateProject :one
-- Null arguments keep the current value.
UPDATE projects SET
    name = COALESCE(sqlc.narg('name')::text, name),
    description = COALESCE(sqlc.narg('description')::text, description),
    updated_at = now()
WHERE id = sqlc.arg('id') RETURNING *;

-- name: DeleteProject :execrows
DELETE FROM projects WHERE id = $1;

-- name: LockProject :one
-- Makes other changes to this project's tasks wait until the transaction ends.
SELECT status FROM projects WHERE id = $1 FOR NO KEY UPDATE;

-- name: LockProjectOfTask :one
-- Like LockProject, for the project that the task belongs to.
SELECT id, status FROM projects
WHERE id = (SELECT project_id FROM tasks WHERE tasks.id = sqlc.arg('task_id'))
FOR NO KEY UPDATE;

-- name: SetProjectStatus :exec
-- Leaves updated_at alone: it is the time of the last edit to the project itself.
UPDATE projects SET status = sqlc.arg('status') WHERE id = sqlc.arg('id');
