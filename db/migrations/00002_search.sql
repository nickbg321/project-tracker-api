-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- These let ILIKE '%text%' avoid reading every project. Tasks need none: they
-- are only searched within one project.
CREATE INDEX projects_name_search_idx ON projects USING gin (name gin_trgm_ops);
CREATE INDEX projects_description_search_idx ON projects USING gin (description gin_trgm_ops);

-- +goose Down
DROP INDEX projects_description_search_idx;
DROP INDEX projects_name_search_idx;
DROP EXTENSION pg_trgm;
