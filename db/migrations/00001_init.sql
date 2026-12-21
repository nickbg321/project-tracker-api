-- +goose Up
CREATE TABLE projects (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    name        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- Names that differ only in case or surrounding spaces count as the same.
CREATE UNIQUE INDEX projects_name_unique ON projects (lower(btrim(name)));

CREATE INDEX projects_newest_idx ON projects (created_at DESC, id DESC);

CREATE TABLE tasks (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    project_id  uuid        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    description text        NOT NULL,
    due_date    date,
    status      text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'in_progress', 'done')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX tasks_project_newest_idx ON tasks (project_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE tasks;
DROP TABLE projects;
