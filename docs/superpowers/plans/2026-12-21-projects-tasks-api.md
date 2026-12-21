# Projects and Tasks API Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A spec-first REST service for projects and tasks, with dev and production Docker setups.

**Architecture:** `api/openapi.yaml` generates the Echo strict server; `db/queries` generates the sqlc
store. Hand-written handlers in `internal/server` connect them. One binary serves and migrates.

**Tech Stack:** Go 1.27, Echo v5.5.0, oapi-codegen v2.9.0, sqlc 1.31.1, pgx v5.13.0, goose v3.30.2,
validator v10.30.6, air v1.68.0, Postgres 18, distroless static-debian13.

**Spec:** `docs/superpowers/specs/2026-12-21-projects-tasks-api-design.md`

## Global Constraints

- Go, code generators and tests run in containers through `make`; no host Go.
- Generated files (`*.gen.go`, `internal/db/`) are checked in and never hand-edited.
- Limits, status names, status codes and JSON names are exactly those in the spec.
- Integration tests use only `TEST_DATABASE_URL`, never the dev database.
- Commit after each task only if the user has asked for a git repository.

## Review Focus

1. Whitespace-only name or description: 422, not a blank record (Task 2).
2. Text containing `\u0000`, which Postgres rejects: 422, not 500 (Task 2).
3. Creating or listing tasks for a missing project: 404, not 500 or an empty list (Task 3).
4. Impossible date (`2026-02-30`) or malformed UUID: 400 with the JSON error shape (Task 2).
5. `offset` past the end: 200 with `items: []` (not `null`) and the correct `total` (Task 3).

## Files

- `api/openapi.yaml`, `api/oapi-codegen.yaml`: contract and generator config
- `internal/api/api.gen.go`: generated server and types
- `db/migrations/00001_init.sql`, `db/queries/{projects,tasks}.sql`, `sqlc.yaml`; `db/embed.go` embeds migrations
- `internal/db/`: generated store
- `internal/server/{server,projects,tasks,errors,validation}.go`: wiring, handlers, errors, validation
- `cmd/api/main.go`: config, subcommands, graceful shutdown
- `Dockerfile` (`dev`, `build`, `production` targets), `compose.yaml`, `.air.toml`, `.dockerignore`, `.gitignore`, `Makefile`, `README.md`

---

### Task 1: Contract, schema and generation

**Interfaces - Produces:**
- `api.StrictServerInterface` with operations `ListProjects`, `CreateProject`, `GetProject`, `UpdateProject`,
  `DeleteProject`, `ListTasks`, `CreateTask`, `GetTask`, `UpdateTask`, `DeleteTask`, `GetHealth`
- Schemas `Project`, `ProjectInput`, `ProjectList`, `Task`, `TaskInput`, `TaskList`, `TaskStatus`, `Error`, `FieldError`
- `db.Querier` with `ListProjects`, `CountProjects`, `CreateProject`, `GetProject`, `UpdateProject`,
  `DeleteProject`, `ListTasks`, `CountTasks`, `CreateTask`, `GetTask`, `UpdateTask`, `DeleteTask`

- [ ] **Step 1:** Write `Makefile` targets `generate`, `test`, `test-unit`, `test-integration`, `lint` (gofmt and vet),
  `dev`, `down`, `image`. Go targets use `golang:1.27` with named volumes for the module and build caches.
- [ ] **Step 2:** Write `openapi.yaml` (3.0.3) from the spec. Length rules are `notblank,nonul,max=N` for required
  text and `omitempty,nonul,max=N` for optional; `status` uses `omitempty,oneof=open in_progress done`;
  `limit` and `offset` are `int32`. Generate with `echo5-server`, `strict-server`, `models`.
- [ ] **Step 3:** Write the migration. UUID keys default to `uuidv7()`; `tasks.project_id` references `projects`
  with `ON DELETE CASCADE`; `status` has a check constraint; `due_date` is `date NULL`; index
  `(project_id, created_at DESC, id DESC)`. Include a down migration.
- [ ] **Step 4:** Write queries. Lists order by `created_at DESC, id DESC`. Every task query returns `overdue` as
  `COALESCE(due_date < (now() AT TIME ZONE 'UTC')::date AND status <> 'done', false)::boolean`.
  Status and overdue filters are nullable `sqlc.narg`s, shared by list and count. Deletes are `:execrows`.
- [ ] **Step 5:** Run `make generate`, then compile. Expected: both succeed and a second generate changes nothing.

### Task 2: HTTP layer, validation and errors

**Interfaces - Consumes:** Task 1's types. **Produces:** `server.New(q db.Querier, ping func(context.Context) error, log *slog.Logger) *echo.Echo`

- [ ] **Step 1:** Write failing tests in `internal/server/server_test.go`, using a fake `db.Querier`:
  - `TestCreateProject`: 201, body echoes name and description
  - `TestValidation`, table: empty name, `"   "`, 201-character name, `"a\u0000b"`, empty task description,
    status `overdue`, `limit=0`, `limit=101`, `offset=-1`: each 422, `code == "validation_failed"`, correct `fields[0].field`
  - `TestNameLengthCountsCharacters`: 200 Cyrillic characters gives 201
  - `TestMalformed`, table: broken JSON, empty body, `dueDate: "2026-02-30"`, `/projects/nope`: each 400, `code == "bad_request"`
  - `TestNotFound`: missing project, missing task, unknown route: 404, `code == "not_found"`
  - `TestInternalErrorIsHidden`: fake returns `errors.New("secret")`: 500, body lacks `secret`
  - `TestHealth`: `/health` 200, or 503 when ping fails
- [ ] **Step 2:** Run `make test-unit`. Expected: fails because `server.New` is undefined.
- [ ] **Step 3:** Implement. A strict middleware validates each request object; custom rules `notblank` and `nonul`;
  field names come from JSON tags. One Echo error handler writes every error. Body limit 1 MiB; recover and
  request logging middleware. `pgx.ErrNoRows` and zero deleted rows map to 404; foreign key violation `23503` maps to 404.
  Default status `open` and limit 20 are applied in handlers.
- [ ] **Step 4:** Run `make test-unit`. Expected: PASS.

### Task 3: Real database behaviour

**Interfaces - Consumes:** `server.New`. **Produces:** `dbmigrate.Up(ctx context.Context, databaseURL string) error` in `internal/dbmigrate/migrate.go`

- [ ] **Step 1:** Write tests in `internal/server/integration_test.go` (build tag `integration`), each on its own schema
  or database so they can run in parallel:
  - `TestProjectLifecycle`: create, get, update, list, delete, then 404
  - `TestDeleteProjectDeletesTasks`: the task then returns 404
  - `TestTasksOfMissingProject`: create and list both 404
  - `TestOverdue`: yesterday/open true; yesterday/in_progress true; yesterday/done false; today/open false; no date false
  - `TestTaskFilters`: `status=done`, `overdue=true`, `overdue=false` return exact IDs and matching `total`
  - `TestPagination`: 3 rows; `limit=2` returns the newest 2 with total 3; `offset=10` returns `[]` with total 3
  - `TestPutClearsDueDate`: a PUT without `dueDate` removes it
- [ ] **Step 2:** Run `make test-integration`, which starts a throwaway tmpfs Postgres. Expected: fails on missing `dbmigrate.Up`.
- [ ] **Step 3:** Implement `dbmigrate.Up` with embedded goose migrations; fix whatever the tests reveal.
- [ ] **Step 4:** Run `make test`. Expected: unit and integration PASS.

### Task 4: Binary, Docker and docs

**Interfaces - Consumes:** `server.New`, `dbmigrate.Up`

- [ ] **Step 1:** Implement `main.go`: `DATABASE_URL` (required), `PORT` (default 8080); `serve`, `migrate`, and non-zero
  exit for an unknown subcommand; HTTP timeouts; SIGTERM drains for up to 10 seconds.
- [ ] **Step 2:** Write the Dockerfile. `dev` runs air; `production` is `gcr.io/distroless/static-debian13:nonroot`
  with a static, trimmed binary only.
- [ ] **Step 3:** Write `compose.yaml`: Postgres 18 with healthcheck and named volume; the API waits for healthy,
  migrates, then hot reloads. Ports bind to `127.0.0.1`.
- [ ] **Step 4:** Verify dev: `make dev`, create a project and an overdue task with curl, edit a Go file and see a rebuild.
- [ ] **Step 5:** Verify production: `make image`; run `migrate` then `serve` against a throwaway Postgres; `/health` is 200;
  the image user is non-root; `docker stop` exits 0.
- [ ] **Step 6:** Write `README.md`: quick start, make targets, configuration, curl examples, production deployment, no-auth warning.
- [ ] **Step 7:** Run `make generate lint test`. Expected: no generated changes, all pass.
