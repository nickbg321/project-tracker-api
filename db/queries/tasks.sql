-- A task is overdue when its due date is before today in UTC and it is not done.
-- sqlc has no query fragments, so keep the expression identical in every query.

-- name: ListTasks :many
SELECT *, COALESCE(due_date < (now() AT TIME ZONE 'UTC')::date AND status <> 'done', false)::boolean AS overdue
FROM tasks
WHERE project_id = sqlc.arg('project_id')
  AND (sqlc.narg('search')::text IS NULL OR description ILIKE sqlc.narg('search'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('overdue')::boolean IS NULL OR
       COALESCE(due_date < (now() AT TIME ZONE 'UTC')::date AND status <> 'done', false)::boolean = sqlc.narg('overdue'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountTasks :one
SELECT count(*) FROM tasks
WHERE project_id = sqlc.arg('project_id')
  AND (sqlc.narg('search')::text IS NULL OR description ILIKE sqlc.narg('search'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('overdue')::boolean IS NULL OR
       COALESCE(due_date < (now() AT TIME ZONE 'UTC')::date AND status <> 'done', false)::boolean = sqlc.narg('overdue'));

-- name: ListTasksOfProjects :many
-- The limit and offset apply to each project.
SELECT t.*, COALESCE(t.due_date < (now() AT TIME ZONE 'UTC')::date AND t.status <> 'done', false)::boolean AS overdue
FROM projects p CROSS JOIN LATERAL (
    SELECT * FROM tasks
    WHERE project_id = p.id
      AND (sqlc.narg('search')::text IS NULL OR description ILIKE sqlc.narg('search'))
      AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
      AND (sqlc.narg('overdue')::boolean IS NULL OR
           COALESCE(due_date < (now() AT TIME ZONE 'UTC')::date AND status <> 'done', false)::boolean = sqlc.narg('overdue'))
    ORDER BY created_at DESC, id DESC
    LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset')
) t
WHERE p.id = ANY(sqlc.arg('project_ids')::uuid[])
ORDER BY t.project_id, t.created_at DESC, t.id DESC;

-- name: CountTasksOfProjects :many
-- Projects without matching tasks are left out.
SELECT project_id, count(*) AS total FROM tasks
WHERE project_id = ANY(sqlc.arg('project_ids')::uuid[])
  AND (sqlc.narg('search')::text IS NULL OR description ILIKE sqlc.narg('search'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('overdue')::boolean IS NULL OR
       COALESCE(due_date < (now() AT TIME ZONE 'UTC')::date AND status <> 'done', false)::boolean = sqlc.narg('overdue'))
GROUP BY project_id;

-- name: CreateTask :one
INSERT INTO tasks (project_id, description, due_date, status) VALUES ($1, $2, $3, $4)
RETURNING *, COALESCE(due_date < (now() AT TIME ZONE 'UTC')::date AND status <> 'done', false)::boolean AS overdue;

-- name: GetTask :one
SELECT *, COALESCE(due_date < (now() AT TIME ZONE 'UTC')::date AND status <> 'done', false)::boolean AS overdue
FROM tasks WHERE project_id = sqlc.arg('project_id') AND id = sqlc.arg('id');

-- name: UpdateTask :one
-- Null arguments keep the current value, except that due_date can itself be set
-- to null, so set_due_date says whether to change it.
UPDATE tasks SET
    description = COALESCE(sqlc.narg('description')::text, description),
    due_date = CASE WHEN sqlc.arg('set_due_date')::boolean THEN sqlc.narg('due_date')::date ELSE due_date END,
    status = COALESCE(sqlc.narg('status')::text, status),
    updated_at = now()
WHERE project_id = sqlc.arg('project_id') AND id = sqlc.arg('id')
RETURNING *, COALESCE(due_date < (now() AT TIME ZONE 'UTC')::date AND status <> 'done', false)::boolean AS overdue;

-- name: DeleteTask :execrows
DELETE FROM tasks WHERE project_id = sqlc.arg('project_id') AND id = sqlc.arg('id');

-- name: CountProjectTasks :one
SELECT count(*) AS total, count(*) FILTER (WHERE status <> 'done') AS unfinished
FROM tasks WHERE project_id = $1;
