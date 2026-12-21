-- +goose Up
ALTER TABLE projects ADD COLUMN status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed'));

-- The rule is projectStatus in internal/service/status.go, which keeps the
-- column right from here on.
UPDATE projects SET status = 'completed'
WHERE EXISTS (SELECT FROM tasks WHERE project_id = projects.id)
  AND NOT EXISTS (SELECT FROM tasks WHERE project_id = projects.id AND status <> 'done');

CREATE INDEX projects_status_newest_idx ON projects (status, created_at DESC, id DESC);

-- +goose Down
DROP INDEX projects_status_newest_idx;
ALTER TABLE projects DROP COLUMN status;
