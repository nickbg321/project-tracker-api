# GraphQL API Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Serve projects and tasks over GraphQL beside REST, with a number of SQL queries that does not grow with the number of results, and a playground in development.

**Architecture:** gqlgen generates `internal/graphql` from `api/schema.graphql`. Resolvers call `internal/service`; nested fields go through per-request dataloaders backed by new batched service methods. `cmd/api` mounts the handler on the existing Echo server.

**Tech Stack:** Go 1.27, gqlgen v0.17.98, dataloadgen v0.0.10, sqlc 1.31.1, pgx v5, Echo v5, Postgres 18.

**Spec:** `docs/superpowers/specs/2026-12-21-graphql-api-design.md`

## Global Constraints

- REST behaviour does not change; assertions in existing REST tests stay as they are.
- `internal/graphql` imports `internal/service`, never `internal/db` or `internal/rest` (tests may import helpers).
- No migrations. Never edit generated files by hand; run `make generate`.
- `DEBUG` defaults to false and is true in `.env.example`. It controls `/playground`, introspection and suggestions.
- Complexity limit: 10,000 per request. A database field costs 10 extra.
- Page limits: 1 to 100, default 20, enforced by the service.
- Error codes: `bad_request`, `not_found`, `project_name_taken`, `validation_failed`, `unavailable`, `internal_error`, `query_too_complex`.
- Work on a branch, `graphql-api`. Leave the uncommitted `.idea` change alone.

## Review Focus

1. A small query whose fragments each spread the next one twice, 40 levels deep: refused at once. gqlgen's own complexity
   extension takes twice as long per level (measured: 0.35 s at 22), so it must not be used. Task 4.
2. `dueDate: ""` or `"2027-02-30"`: `bad_request`. gqlgen's own `Date` accepts `""` as year 1. Task 3.
3. A malformed id, or a `limit` beyond 32 bits: `bad_request` for the client, not `internal_error` in the log. Task 2.
4. The same project's `tasks` requested twice under aliases with different filters: each gets its own result. Task 2.
5. The database fails during a nested batch: `unavailable`, with no driver text in the response. Task 2.

## Files

| File | Responsibility |
|---|---|
| `db/queries/{projects,tasks}.sql` | three batched queries |
| `internal/service/{projects,tasks}.go` | batched methods, separate list and count, `Validate` |
| `internal/dbtest/dbtest.go` | test databases, shared by REST, service and GraphQL tests |
| `api/schema.graphql`, `api/gqlgen.yaml` | contract and generator settings |
| `internal/graphql/model/` | page types, scalars, generated inputs |
| `internal/graphql/schema.resolvers.go`, `convert.go` | resolvers; input conversion |
| `internal/graphql/loaders.go`, `errors.go`, `cost.go`, `handler.go` | batching; error mapping; complexity; assembly |
| `internal/config/config.go`, `cmd/api/main.go` | `DEBUG`; mounting |

---

### Task 1: Batched service methods

**Files:** Modify `db/queries/projects.sql`, `db/queries/tasks.sql`, `internal/service/projects.go`, `internal/service/tasks.go`, `internal/rest/integration_test.go`. Create `internal/dbtest/dbtest.go`, `internal/service/batch_integration_test.go`.

**Interfaces — Produces:**

```go
func (q ProjectQuery) Validate() error
func (q TaskQuery) Validate() error
func (s *Service) FindProjects(ctx context.Context, q ProjectQuery) ([]Project, error)
func (s *Service) CountProjects(ctx context.Context, q ProjectQuery) (int64, error)
func (s *Service) ProjectsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Project, error)
func (s *Service) TasksByProject(ctx context.Context, projectIDs []uuid.UUID, q TaskQuery) (map[uuid.UUID][]Task, error)
func (s *Service) TaskCountsByProject(ctx context.Context, projectIDs []uuid.UUID, q TaskQuery) (map[uuid.UUID]int64, error)

// package dbtest, build tag integration
func NewDatabase(t *testing.T) string                               // today's newDatabase, moved
func NewStore(t *testing.T, tracer pgx.QueryTracer) service.Store   // today's newStore, moved; nil tracer allowed
```

Ids without data are missing from the maps. Repeated ids are harmless. `limit` and `offset` apply per project.

- [ ] **Step 1:** Move the database helpers to `internal/dbtest`. In the REST tests, keep `newDatabase` and `newStore` as one-line wrappers. Run `make test-integration`; expected: PASS.
- [ ] **Step 2: Write failing integration tests** in `package service_test`:
  - `TestTasksByProject`: projects A (3 tasks), B (1 task), C (none). `Limit: 2` over `[A, B, C, A]` gives A its 2 newest, newest first, B its 1, and no key for C. `Offset: 2` gives A its oldest and no key for B.
  - `TestTasksByProjectFilters`: `Q`, `Status` and `Overdue` each return exactly what `ListTasks` returns for the same project.
  - `TestTaskCountsByProject`: counts are A=3, B=1, no C; with `Limit: 1` they are the same; with `Status: done` only done tasks count.
  - `TestProjectsByID`: two known ids and one unknown give exactly the two.
  - `TestBatchLimits`: `Limit: 101` gives a `*service.ValidationError` with field `limit` from `TasksByProject` and `FindProjects`.
- [ ] **Step 3:** Run `make test-integration`; expected: build failure, methods undefined.
- [ ] **Step 4: Add the queries.** `GetProjects :many` selects projects with `id = ANY(sqlc.arg('ids')::uuid[])`. `CountTasksOfProjects :many` returns `project_id, count(*) AS total` grouped by project, with the filters of `CountTasks`. The third (tested with sqlc and Postgres 18: 2.8 ms for 100 projects):

```sql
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
```

- [ ] **Step 5:** Run `make generate`, then implement the methods. `Validate` calls `check`, and every method validates. `ListProjects` becomes `FindProjects` plus `CountProjects`, with the same result as before.
- [ ] **Step 6:** Run `make test lint`; expected: PASS.
- [ ] **Step 7:** Commit: `feat: add batched project and task lookups to the service`.

---

### Task 2: GraphQL queries with batching

**Files:** Create `api/schema.graphql`, `api/gqlgen.yaml`, `internal/graphql/{handler,loaders,errors,convert}.go`, `internal/graphql/model/model.go`, `internal/graphql/{handler_test,integration_test}.go`. Generated: `internal/graphql/{generated,resolver,schema.resolvers}.go`, `internal/graphql/model/inputs.gen.go`. Modify `Makefile`, `go.mod`.

**Interfaces**
- Consumes: Task 1.
- Produces:

```go
type Options struct {
    Debug     bool          // allows introspection and suggestions
    Log       *slog.Logger
    BatchWait time.Duration // how long a batch collects keys; 0 means 1ms
}
func NewHandler(svc *service.Service, opts Options) http.Handler // POST with JSON only

type Resolver struct{ svc *service.Service }

// package model
type ProjectPage struct { Query service.ProjectQuery; Limit, Offset int32 }
type TaskPage struct { ProjectID uuid.UUID; Query service.TaskQuery; Limit, Offset int32 }
type InputError struct{ Message string } // a value of the wrong form; safe to show
```

- [ ] **Step 1: Write the schema.** Copy the types from the spec, one field per line, with a description on every type and on each field whose meaning is not obvious (use the wording of `api/openapi.yaml`). Add `scalar UUID`, `scalar Time`, `scalar Date`, and:

```graphql
input CreateProjectInput { name: String!  description: String }
input UpdateProjectInput { name: String  description: String }
input CreateTaskInput { description: String!  dueDate: Date  status: TaskStatus }
input UpdateTaskInput { description: String  dueDate: Date  status: TaskStatus }
```

- [ ] **Step 2: Write `api/gqlgen.yaml`** (tested; paths are relative to the repository root):

```yaml
schema: [api/schema.graphql]
exec: { filename: internal/graphql/generated.go, package: graphql }
model: { filename: internal/graphql/model/inputs.gen.go, package: model }
resolver: { layout: follow-schema, dir: internal/graphql, package: graphql, filename_template: "{name}.resolvers.go" }
nullable_input_omittable: true
omit_slice_element_pointers: true
skip_mod_tidy: true
models:
  UUID: { model: projects-and-tasks-api/internal/graphql/model.UUID }
  Date: { model: projects-and-tasks-api/internal/graphql/model.Date }
  Int: { model: github.com/99designs/gqlgen/graphql.Int32 }
  Project: { model: projects-and-tasks-api/internal/service.Project, fields: { tasks: { resolver: true } } }
  Task: { model: projects-and-tasks-api/internal/service.Task, fields: { project: { resolver: true } } }
  ProjectPage: { model: projects-and-tasks-api/internal/graphql/model.ProjectPage, fields: { items: { resolver: true }, total: { resolver: true } } }
  TaskPage: { model: projects-and-tasks-api/internal/graphql/model.TaskPage, fields: { items: { resolver: true }, total: { resolver: true } } }
  ProjectStatus:
    model: projects-and-tasks-api/internal/service.ProjectStatus
    enum_values:
      PENDING: { value: projects-and-tasks-api/internal/service.ProjectPending }
      COMPLETED: { value: projects-and-tasks-api/internal/service.ProjectCompleted }
  TaskStatus:
    model: projects-and-tasks-api/internal/service.Status
    enum_values:
      OPEN: { value: projects-and-tasks-api/internal/service.StatusOpen }
      IN_PROGRESS: { value: projects-and-tasks-api/internal/service.StatusInProgress }
      DONE: { value: projects-and-tasks-api/internal/service.StatusDone }
```

- [ ] **Step 3:** Write `model.go`: the types above, and `MarshalUUID`/`UnmarshalUUID` and `MarshalDate`/`UnmarshalDate`. Both unmarshallers return `*InputError` for anything malformed: `ids must be UUIDs`, `dates must be real and written as YYYY-MM-DD`. Run `go get -tool github.com/99designs/gqlgen@v0.17.98` and `go get github.com/vikstrous/dataloadgen@v0.0.10`, both through `$(GO_RUN)`. Add `$(GO_RUN) go tool gqlgen generate --config api/gqlgen.yaml` as the last line of `generate` and update its help text. Run `make generate tidy`.
- [ ] **Step 4: Write failing unit tests** with a fake store like the one in `internal/rest/server_test.go`:
  - `TestErrors`, one case per row. Every response has `extensions.code` as shown:

    | Cause | Code | Also |
    |---|---|---|
    | `project(id: "x")` | `bad_request` | message `ids must be UUIDs`; nothing logged |
    | `projects(limit: 99999999999)` | `bad_request` | nothing logged |
    | `projects(limit: 101) { limit }` | `validation_failed` | `extensions.fields` is `[{field: "limit", message: ...}]`; no store call |
    | store fails with `context.DeadlineExceeded` | `unavailable` | message `Service Unavailable` |
    | store fails with `errors.New("secret")` | `internal_error` | `secret` is logged and not in the body |
    | store panics | `internal_error` | logged |

  - `TestMissingIsNull`: `project` and `task` with unknown ids give `null` and no `errors`.
  - `TestIntrospection`: `{ __schema { types { name } } }` succeeds with `Debug: true` and fails with `false`. `{ projecx }` contains `Did you mean` only with `true`.
  - `TestOnlyJSONPost`: a GET and a form POST do not run the query.
- [ ] **Step 5: Write failing integration tests**, using a `pgx.QueryTracer` that counts queries and `BatchWait: 50 * time.Millisecond`, so slow machines cannot split a batch:
  - `TestQueryCounts`, each with 3 and with 30 projects of 2 tasks: `projects { items { name } }` = 1; plus `tasks { items { id } }` = 2; plus both `total` = 4; `projects { items { tasks { items { project { name } } } } }` = 3.
  - `TestNestedTasks`: `tasks(limit: 1)` gives each project its own newest task and its full `total`. A project without tasks has `items: []` and `total: 0`.
  - `TestAliases`: `open: tasks(status: OPEN)` and `done: tasks(status: DONE)` on several projects return different, correct lists.
  - `TestNestedBatchFailure`: a store wrapper whose `ListTasksOfProjects` returns `context.DeadlineExceeded` gives `unavailable`.
  - `TestQueries`: `projects` with `q`, `status` and paging, `project`, and `task` with every scalar field. Enums are upper case, `dueDate` is `YYYY-MM-DD`, and a task of another project is `null`.
- [ ] **Step 6:** Run `make test`; expected: FAIL.
- [ ] **Step 7: Implement.**
  - `loaders.go`: a `loaders` value is created per HTTP request and kept in its context. It holds one `dataloadgen` loader for projects by id, and one per distinct `TaskQuery` for tasks and for counts. The map key is a comparable struct with the dereferenced filter values; for counts, leave limit and offset out. Guard the maps with a mutex. Create every loader with `WithoutCache()`, so a mutation never sees older data, and `WithWait`. Fill results in key order: a missing list is empty, a missing count is 0, and a missing project is `&service.NotFoundError{Resource: "project"}`.
  - Resolvers: `Projects` and `Tasks` call `Validate` and return a page without running SQL; `items` and `total` load on demand. `Project` and `Task` on `Query` turn `NotFoundError` into `nil, nil`.
  - `errors.go`: an error presenter. A `*gqlerror.Error` that wraps nothing was made by gqlgen and passes unchanged. `*model.InputError`, gqlgen's `IntegerError` and `NumberOverflowError`, and `strconv.NumError` are `bad_request`. The service's error types and `IsUnavailable` map to the codes above. Anything else is logged and becomes `internal_error` with message `Internal Server Error`. Keep the path. The recover function logs the panic and stack and returns a plain error.
  - `handler.go`: `handler.New`, only `transport.POST{}`, `extension.Introspection{}` only with `Debug`, `SetDisableSuggestion(!Debug)`. No query cache: without authentication, up to 1 MiB per entry is a memory risk.
- [ ] **Step 8:** Run `make test lint`; expected: PASS.
- [ ] **Step 9:** Commit: `feat: add GraphQL queries with batched nested data`.

---

### Task 3: GraphQL mutations

**Files:** Modify `internal/graphql/schema.resolvers.go`, `internal/graphql/convert.go`, both test files.

**Interfaces — Consumes:** Task 2's `Options`, `NewHandler`, `model.InputError`.

- [ ] **Step 1: Write failing tests.**
  - Unit, `TestNullInputs`: `updateProject(input: {name: null})`, `createProject(input: {name: "x", description: null})`, `updateTask` with `description: null` and with `status: null` give `bad_request` and message `field "<name>" must not be null`, without a store call. The same holds when the null comes from a variable.
  - Unit, `TestBadDates`: `dueDate` of `""`, `"2027-02-30"` and `"2027-01-31T00:00:00Z"` give `bad_request`.
  - Integration, `TestMutations`: create, update and delete a project and a task. Deletes return the id. Fields left out keep their value, `dueDate: null` clears the date, and an empty `input: {}` changes nothing.
  - Integration, `TestMutationErrors`: a taken name gives `project_name_taken`; an unknown project or task gives `not_found`; a blank name gives `validation_failed`.
  - Integration, `TestMutationsSeeNewData`: one request with two aliased `createTask` calls, each selecting `project { status tasks { total } }`, reports totals 1 and 2. One request that sets the only task to `DONE` and then to `OPEN` reports `COMPLETED`, then `PENDING`.
- [ ] **Step 2:** Run `make test`; expected: FAIL with `not implemented`.
- [ ] **Step 3: Implement** the six mutations. In `convert.go` add `func notNull[T any](field string, v graphql.Omittable[*T]) (*T, error)`: nil when left out, `*model.InputError` when null. Set `ClearDueDate` when `dueDate` is set and null.
- [ ] **Step 4:** Run `make test lint`; expected: PASS.
- [ ] **Step 5:** Commit: `feat: add GraphQL mutations`.

---

### Task 4: Complexity limit

**Files:** Create `internal/graphql/cost.go`, `internal/graphql/cost_test.go`. Modify `internal/graphql/handler.go`.

**Interfaces — Produces:** `const maxCost = 10_000`; `type costLimit struct{}`, a gqlgen `OperationContextMutator`.

- [ ] **Step 1: Write failing tests** through `NewHandler`, with a fake store that counts calls. "All fields" means every scalar field of the type.
  - Accepted: `projects(limit: 100)` with all fields, `total`, and `tasks(limit: 10)` with `total` and all task fields (cost 9,923).
  - Refused, with code `query_too_complex` and no store calls: the same with `tasks(limit: 100)`; the same with the limits given as variables; and 1,000 aliased `deleteProject` mutations.
  - `TestDeepNesting`: `projects { items { tasks { items { project { tasks ... } } } } }`, 30 levels deep with `limit: 100`, is refused, so the cost does not overflow.
  - `TestRepeatedFragments`: 40 fragments on `Query`, each spreading the next one twice and the last selecting `__typename`, is refused within 1 second.
  - `TestIntrospectionIsFree`: with `Debug`, the standard introspection query is accepted.
- [ ] **Step 2:** Run `make test-unit`; expected: FAIL. Give the test process a 60 s timeout.
- [ ] **Step 3: Implement.** Walk the operation after validation and calculate each fragment once. The cost of a selection set is a pair, because the page's `limit` applies only to `items`:

```
cost(set) = (flat, perItem), summed over its selections:
  scalar or enum field     flat += 1
  page field "items"       flat += 1;  perItem += flat of its children
  projects, tasks          flat += 1 + 10 + children.flat + clamp(limit, 1, 100) * children.perItem
  other object fields      flat += 1 + children.flat
  +10 more for             project, task, Task.project, total, and every mutation
  __schema, __type         flat += 1, children ignored
  fragment                 add both parts; remember the result by fragment name
```

  Every sum and product stops at `maxCost + 1`, which rules out overflow. Read `limit` with `field.ArgumentMap(opCtx.Variables)`; a value that is not a number counts as 100. The error message is `the request is too complex: ask for fewer items or fields`.
- [ ] **Step 4:** Run `make test lint`; expected: PASS.
- [ ] **Step 5:** Commit: `feat: limit the complexity of GraphQL requests`.

---

### Task 5: DEBUG setting, serving and documentation

**Files:** Modify `internal/config/config.go`, `internal/config/config_test.go`, `cmd/api/main.go`, `cmd/api/main_test.go`, `.env.example`, `README.md`, the package comment in `internal/service/service.go`. Create `httpclient/graphql.http`.

**Interfaces**
- Consumes: `graphql.NewHandler`, `graphql.Options`.
- Produces: `Config.Debug bool` (`env:"DEBUG" envDefault:"false"`); in `cmd/api`, `func newServer(svc *service.Service, ping func(context.Context) error, cfg config.Config, log *slog.Logger) http.Handler`.

- [ ] **Step 1: Write failing tests.**
  - `TestDebug`: unset or empty is false, `true` is true, `maybe` is an error that names `DEBUG`.
  - `TestRoutes`: with `Debug` true, `GET /playground` is 200 HTML that contains `/graphql`; with false it is 404. In both, `POST /graphql` with `{ __typename }` is 200, `GET /graphql` is 405, and `GET /health` is 200. A `POST /graphql` body over 1 MiB is 413.
- [ ] **Step 2:** Run `make test-unit`; expected: FAIL.
- [ ] **Step 3: Implement.** `newServer` takes the Echo instance from `rest.New` and adds `POST /graphql`, plus `GET /playground` with `playground.Handler("Projects and Tasks API", "/graphql")` when `Debug` is true. `serve` uses it. Document `Debug` in the config as the switch for development features, never for production.
- [ ] **Step 4:** Add `DEBUG=true` to `.env.example`, with a comment that sets it apart from `DEBUG_PORT`.
- [ ] **Step 5: Document.** README: a GraphQL section (endpoint, playground, an example with nested tasks, complexity limit, error codes, internet access for the playground); `DEBUG` in the settings table; a note for existing `.env` files; the structure diagram; and how to change the schema. Change the sentences that call GraphQL a future option or the API REST only. `httpclient/graphql.http`: one request per operation, in the style of `projects.http`.
- [ ] **Step 6:** Run `make test lint image`; expected: PASS and a built image.
- [ ] **Step 7: Check it for real.** Run `make dev` with `DEBUG=true` in `.env` (ask before editing the user's file) and `make seed`. Open `/playground`, see the schema, and run the nested query from the README. Stop only what you started.
- [ ] **Step 8:** Commit: `feat: serve GraphQL and a development playground`.
