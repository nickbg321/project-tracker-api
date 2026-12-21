# Project Status Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every project says whether it is `pending` or `completed`, and the project list can be filtered by that.

**Architecture:** `projects.status` is a stored column. `internal/service` keeps it right: a Go function decides it,
in the same transaction as each task change that can affect it, with the project row locked. The frontend shows it as
a badge and filters by it through the URL.

**Tech Stack:** Go 1.27, Echo, oapi-codegen, sqlc, pgx v5, goose, Postgres 18; React 19, TanStack Router and Query,
shadcn/ui, Vitest, MSW, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-21-project-status-design.md`

Paths starting with `web/` mean `../projects-and-tasks-frontend/`; all others are in this repository.

## Global Constraints

- Statuses are exactly `pending` and `completed`; labels are `Pending` and `Completed`.
- A project without tasks is `pending`. A status change never touches the project's `updatedAt`.
- The rule lives in one Go function in `internal/service`. Only the migration and the seed repeat it, each with a
  comment that points to that function.
- Never edit `internal/api/api.gen.go`, `internal/db/` or `web/src/api/schema.gen.ts` by hand; use `make generate` and
  `npm run generate`.
- Go runs only through `make`. Tests never use the dev database.
- `make dev` is running and applies a migration as soon as it is saved, once. Write `00003` complete in one save; do
  not edit it afterwards without checking what the dev database has.
- Neither folder is a git repository, so there are no commit steps.

## Review Focus

1. Two requests finish a project's last two tasks at the same time: `completed` (Task 1).
2. A task that is already done is added to an empty project, or a done task is set to done again: `completed` (Task 1).
3. Going back to the list right after finishing a project's last task: the old status is never shown (Task 3).
4. `?status=done` or other nonsense in the project list URL: ignored, not an error page (Task 4).
5. The last page empties while a status filter is on: moves to the last page that exists and keeps the filter (Task 4).

---

### Task 1: The API stores and returns the status

**Files:**
- Create: `db/migrations/00003_project_status.sql`, `internal/service/store.go`, `internal/service/status.go`,
  `internal/service/status_test.go`
- Modify: `db/queries/projects.sql`, `db/queries/tasks.sql`, `api/openapi.yaml`, `internal/service/{service,projects,tasks}.go`,
  `internal/rest/projects.go`, `cmd/api/main.go`
- Test: `internal/service/service_test.go`, `internal/rest/server_test.go`, `internal/rest/integration_test.go`

**Interfaces - Produces:**
- `type ProjectStatus string` with `ProjectPending = "pending"`, `ProjectCompleted = "completed"` (`internal/service/status.go`)
- `func projectStatus(total, unfinished int64) ProjectStatus` (same file)
- `Project.Status ProjectStatus` in `service.Project`
- `type Store interface { db.Querier; InTx(ctx context.Context, fn func(db.Querier) error) error }` and
  `func NewStore(pool *pgxpool.Pool) Store` (`internal/service/store.go`); `service.New` takes a `Store`
- sqlc queries: `LockProject :one` (returns `status`), `SetProjectStatus :exec`, `CountProjectTasks :one` (`total`, `unfinished`)
- OpenAPI schema `ProjectStatus`; `Project.status` is required

- [ ] **Step 1: Write the migration**

```sql
-- +goose Up
ALTER TABLE projects ADD COLUMN status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed'));

-- The rule is projectStatus in internal/service/status.go, which keeps the column right from here on.
UPDATE projects SET status = 'completed'
WHERE EXISTS (SELECT FROM tasks WHERE project_id = projects.id)
  AND NOT EXISTS (SELECT FROM tasks WHERE project_id = projects.id AND status <> 'done');

CREATE INDEX projects_status_newest_idx ON projects (status, created_at DESC, id DESC);

-- +goose Down
DROP INDEX projects_status_newest_idx;
ALTER TABLE projects DROP COLUMN status;
```

- [ ] **Step 2: Add the queries**

```sql
-- name: LockProject :one
-- Makes other changes to this project's tasks wait until the transaction ends.
SELECT status FROM projects WHERE id = $1 FOR NO KEY UPDATE;

-- name: SetProjectStatus :exec
-- Leaves updated_at alone: it is the time of the last edit to the project itself.
UPDATE projects SET status = sqlc.arg('status') WHERE id = sqlc.arg('id');

-- name: CountProjectTasks :one
SELECT count(*) AS total, count(*) FILTER (WHERE status <> 'done') AS unfinished
FROM tasks WHERE project_id = $1;
```

- [ ] **Step 3: Extend the contract.** Schema `ProjectStatus` (`type: string`, `enum: [pending, completed]`, description
  "Completed when the project has tasks and all of them are done, otherwise pending. Set by the server."). Add
  `status` to `Project`'s properties and `required`; leave `ProjectInput` and `ProjectPatch` alone. Run `make generate`.

- [ ] **Step 4: Write the failing tests**

Unit, `internal/service/status_test.go` (package `service`): `projectStatus(0, 0)` pending, `(3, 1)` pending, `(3, 3)`
pending, `(3, 0)` completed.

Both `fakeStore` types get `InTx` (calls `fn` with the fake itself) and `LockProject`. In `service_test.go`, replace
`createTaskErr` with `lockProjectErr`, set to `pgx.ErrNoRows` in `TestNotFound`: a missing project now shows up at the
lock. In `server_test.go`, add two rows to the table that has the "wrong case" row: `POST /projects` with
`{"name":"a","status":"completed"}` and `PATCH` with `{"status":"completed"}`, both expecting `unknown field "status"`.

Integration, `internal/rest/integration_test.go`. Split `newAPI` so that `newDatabase(t) (url string)` creates the empty
database and calls `t.Parallel()`; `newAPI` migrates it as now and builds the handler with `service.NewStore(pool)`.

```go
func TestProjectStatus(t *testing.T) {
	h := newAPI(t)
	p := createProject(t, h, "P")
	path := "/projects/" + p.Id.String()
	expect := func(step string, want api.ProjectStatus) {
		t.Helper()
		got := decode[api.Project](t, do(t, h, "GET", path, ""), 200)
		list := decode[api.ProjectList](t, do(t, h, "GET", "/projects", ""), 200)
		if got.Status != want || list.Items[0].Status != want || !got.UpdatedAt.Equal(p.UpdatedAt) {
			t.Errorf("%s: got %+v, listed %s, want %s", step, got, list.Items[0].Status, want)
		}
	}
	patch := func(task api.Task, body string) { decode[api.Task](t, do(t, h, "PATCH", taskPath(task), body), 200) }
	remove := func(task api.Task) {
		if rec := do(t, h, "DELETE", taskPath(task), ""); rec.Code != 204 {
			t.Fatalf("delete: %d %s", rec.Code, rec.Body)
		}
	}

	if p.Status != api.Pending {
		t.Errorf("created as %s", p.Status)
	}
	expect("no tasks", api.Pending)
	a := createTask(t, h, p, `{"description":"a","status":"done"}`)
	expect("first task already done", api.Completed)
	b := createTask(t, h, p, `{"description":"b"}`)
	expect("open task added", api.Pending)
	patch(b, `{"status":"in_progress"}`)
	expect("in progress", api.Pending)
	patch(b, `{"status":"done"}`)
	expect("all done", api.Completed)
	patch(b, `{"status":"done"}`)
	expect("done again", api.Completed)
	patch(b, `{"description":"c"}`)
	expect("description only", api.Completed)
	patch(a, `{"status":"open"}`)
	expect("reopened", api.Pending)
	remove(a)
	expect("last unfinished task deleted", api.Completed)
	remove(b)
	expect("last task deleted", api.Pending)
}
```

  Also:
  - `TestProjectStatusWithSimultaneousChanges`: 20 rounds, each with a new project and two open tasks; two goroutines
    PATCH one task each to `done`; the project is then `completed`. Do not call `t.Fatal` from the goroutines.
  - `TestFailedStatusUpdateKeepsTaskUnchanged`: build the handler on a `Store` wrapper whose `InTx` passes on a
    `db.Querier` that fails `SetProjectStatus`. PATCH the only task to `done`: 500, and the task is still `open`.
  - `TestStatusMigration`: on `newDatabase`, use a goose provider over `db.Migrations` (as `dbmigrate.Up` does) to
    `UpTo` 2; insert with SQL a project with no tasks, one with done and open tasks, and one with only done tasks;
    `Up`; expect `pending`, `pending`, `completed`. Then `DownTo` 2 succeeds and the column is gone.

- [ ] **Step 5: Run `make test`.** Expected: it fails to compile, on `InTx`, `NewStore`, `projectStatus`.

- [ ] **Step 6: Implement**
  - `InTx` uses `pgx.BeginFunc` on the pool and passes `queries.WithTx(tx)`. `main.go` uses `service.NewStore(pool)`.
  - A helper runs a task change with the status kept right:
    `func (s *Service) changeTasks(ctx context.Context, projectID uuid.UUID, resource string, change func(db.Querier) error) error`.
    In one `InTx`: `LockProject` (no rows: `NotFoundError{resource}`), `change`, `CountProjectTasks`, then
    `SetProjectStatus` only if `projectStatus` differs from the locked value.
  - `CreateTask` uses it with `"project"`, `DeleteTask` with `"task"`, and `UpdateTask` with `"task"` when
    `patch.Status != nil`; otherwise `UpdateTask` calls the store directly, as now. A change that finds no task
    returns `NotFoundError{"task"}` from inside the transaction. Every query inside uses the `db.Querier` it is given,
    never `s.store`. Remove `foreignKeyViolation`, which the lock makes unreachable.
  - `service.Project` can no longer be converted from `db.Project`; add `toProject(db.Project) Project` and use it.
  - `rest.toProject` sets `Status: api.ProjectStatus(p.Status)`.

- [ ] **Step 7: Run `make fmt lint test`.** Expected: all pass, and the existing not-found tests still see the same messages.

### Task 2: The API filters by status; seed and docs

**Files:**
- Modify: `db/queries/projects.sql`, `api/openapi.yaml`, `internal/service/projects.go`, `internal/rest/projects.go`,
  `db/fixtures/dev.sql`, `README.md`, `httpclient/projects.http`
- Test: `internal/service/service_test.go`, `internal/rest/server_test.go`, `internal/rest/integration_test.go`

**Interfaces:**
- Consumes: `ProjectStatus`, `Project.Status` from Task 1
- Produces: `GET /projects?status=pending|completed`; `ProjectQuery.Status *ProjectStatus`

- [ ] **Step 1: Write the failing tests.** In `server_test.go`'s `TestValidation`: `"unknown project status": {"GET", "/projects?status=done", "", "status"}`.
  Integration `TestProjectStatusFilter`: create, in this order, "Web done" (one done task), "Web open" (one open
  task), "Empty", "Shop done" (one done task), then expect these names and matching totals:

```go
map[string][]string{
	"":                                  {"Shop done", "Empty", "Web open", "Web done"},
	"?status=completed":                 {"Shop done", "Web done"},
	"?status=pending":                   {"Empty", "Web open"},
	"?status=completed&q=web":           {"Web done"},
	"?status=pending&q=shop":            {},
}
```

  and `?status=completed&limit=1&offset=1` returns only "Web done" with `total` 2.

- [ ] **Step 2: Run `make test`.** Expected: the new cases fail, because the parameter is ignored.

- [ ] **Step 3: Implement.** Add `AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))` to
  `ListProjects` and `CountProjects`, and correct the comment above them, which mentions only `search`. Add the
  `status` query parameter to `listProjects` in the contract ("Only return projects with this status"), before `Limit`.
  `ProjectQuery.Status` is validated with `omitempty,oneof=pending completed`. `make generate`, then adapt the callers
  and the fake `CountProjects`, which now takes `db.CountProjectsParams`.

- [ ] **Step 4: Run `make fmt lint test`.** Expected: all pass.

- [ ] **Step 5: Seed.** In `db/fixtures/dev.sql`, before `COMMIT`, set the status of the projects in `seed_projects` from
  their tasks, both ways (`pending` too), writing only rows that differ. Comment: the rule is `projectStatus` in
  `internal/service/status.go`. Check it on a throwaway database, not the dev one: start `postgres` from
  `compose.test.yaml` under its own project name (`docker compose -p status-seed-check -f compose.test.yaml`), apply the
  Up part of the three migrations, run the fixture twice with `projects=2000`, and expect 0 from:

```sql
SELECT count(*) FROM projects p WHERE (status = 'completed') IS DISTINCT FROM
  (SELECT count(*) > 0 AND bool_and(status = 'done') FROM tasks WHERE project_id = p.id);
```

  and more than 0 projects of each status. Then take that compose project down.

- [ ] **Step 6: Docs.** README: the `/projects` row (`filter: status`); a bullet that defines the project status,
  including the empty project, and says that changing tasks with SQL by hand does not update it; and in Production,
  "stop the old version before running migration 00003, because task changes it makes afterwards leave the status
  wrong". `projects.http`: a request "List completed projects", `GET {{host}}/projects?status=completed`.

### Task 3: The frontend shows the status

**Files:**
- Create: `web/src/components/project-status.tsx`
- Modify: `web/openapi/openapi.yaml`, `web/src/api/{projects,tasks}.ts`, `web/src/lib/search.ts`,
  `web/src/pages/{projects-page,project-page}.tsx`, `web/src/test/utils.tsx`
- Test: `web/src/pages/{projects-page,project-page,loading-states}.test.tsx`

**Interfaces:**
- Consumes: `Project.status` from Task 1, and the finished contract from Task 2
- Produces: `type ProjectStatus` (`api/projects.ts`); `PROJECT_STATUSES: Record<ProjectStatus, string>` (`lib/search.ts`);
  `ProjectStatusBadge({ status }: { status: ProjectStatus })`; `refreshProject(queryClient: QueryClient, projectId: string): void` (`api/projects.ts`)

- [ ] **Step 1:** Copy `api/openapi.yaml` over `web/openapi/openapi.yaml`, run `npm run generate`, and give `makeProject`
  `status: 'pending'`.

- [ ] **Step 2: Write the failing tests**
  - `projects-page`: with one pending and one completed project, the rows contain `Pending` and `Completed`.
  - `project-page`: `it.each` over marking the task done, adding a task and deleting a task. The project request
    answers `pending` before the change and `completed` after it; `Pending` is shown, then `Completed`. The heading's
    accessible name stays exactly `Website relaunch`.
  - `loading-states`, in "going back to the project list while it reloads": `does not show the old status after a
    task change`. Open the project from the list, mark the task done, wait until its row is no longer busy, click "All
    projects": the "Loading projects" status shows and `Pending` does not, until the list is released with
    `Completed`.

- [ ] **Step 3: Run `npm test`.** Expected: the new tests fail.

- [ ] **Step 4: Implement**
  - Badge: `Badge` with `variant="outline"`. Completed has a `CircleCheckIcon` in the colours that `task-row.tsx`
    uses for done. Pending has no icon and `text-muted-foreground`.
  - List row: badge before the date, neither shrinks, the name truncates. Project page: beside the `h1`, not inside it,
    wrapping below a long name.
  - `refreshProject` invalidates `projectKeys.detail(projectId)` and removes the cached project lists (`dropLists`).
    The four task mutations call it wherever they invalidate the task lists. Do not wait for it: a slow project
    request must not keep a task dialog open.

- [ ] **Step 5: Run `npm test && npm run typecheck && npm run lint`.** Expected: all pass.

### Task 4: The frontend filters by status

**Files:**
- Create: `web/src/components/filter-menu.tsx`, `web/src/components/project-filter.tsx`
- Modify: `web/src/components/task-filters.tsx`, `web/src/lib/search.ts`, `web/src/api/projects.ts`,
  `web/src/pages/projects-page.tsx`, `web/README.md`, `web/e2e/projects.spec.ts`
- Test: `web/src/lib/lib.test.ts`, `web/src/pages/projects-page.test.tsx`

**Interfaces:**
- Consumes: `PROJECT_STATUSES`, `ProjectStatus` from Task 3
- Produces: `ProjectSearch.status?: ProjectStatus`; `FilterMenu({ active, children }: { active: string; children: ReactNode })`,
  the button and menu shell taken out of `TaskFilters`; `ProjectFilter({ status, onChange })`

- [ ] **Step 1: Write the failing tests**
  - `lib.test.ts`: `parseProjectSearch({ q: 'web', status: 'completed' })` keeps both; `parseProjectSearch({ status: 'done' })`
    is `{}`; `parseTaskSearch({ status: 'completed' })` is `{}`.
  - `projects-page.test.tsx`, `describe('status filter')`:
    - From `/projects?page=2&q=web`, choosing `Completed` gives the URL `{ q: 'web', status: 'completed' }`, the request
      `{ limit: '20', offset: '0', q: 'web', status: 'completed' }` and the button `Filter: Completed`. Choosing `All`
      then gives `{ q: 'web' }`.
    - From `?status=completed`, both typing a search and going to page 2 keep `status`.
    - Nothing matches `?status=completed`, with and without `q`: `No projects match these filters`, and not
      `No projects yet`. With only `q`, the text stays `No projects match your search`.
    - `?status=completed&page=9` with 21 matches ends at `{ status: 'completed', page: 2 }`.
    - `?status=done` sends no `status` and shows the button `Filter`.

- [ ] **Step 2: Run `npm test`.** Expected: the new tests fail.

- [ ] **Step 3: Implement.** `TaskSearch` can no longer extend `ProjectSearch`, because their statuses differ; both
  extend a shared `ListSearch { page?: number; q?: string }`, and both parsers build on one that reads those two.
  The project menu is a "Status" label and the radio items All, Pending, Completed. It has no "Clear filters", because
  All does the same. Search box and filter share one row, laid out as on the project page.

- [ ] **Step 4: Run `npm test && npm run typecheck && npm run lint && npm run build`.** Expected: all pass.

- [ ] **Step 5: README and e2e.** Say in `web/README.md` that projects can be filtered by status. In the e2e test, after
  "Mark done", expect `Completed` on the project page; go to "All projects", search for the name, filter by `Completed`
  and expect one row; filter by `Pending` and expect `No projects match these filters`; then return to the project
  through `Completed` and carry on with the existing steps.

- [ ] **Step 6: Check it for real.** With `make dev` running, confirm in its log that the API restarted, and run the
  consistency query from Task 2, Step 5 read-only on the dev database: expect 0. If it is not 0, report it; do not fix
  the data unasked. Run `npm run test:e2e`: expect all to pass. Look at the list and project pages in light, dark and
  phone width.
