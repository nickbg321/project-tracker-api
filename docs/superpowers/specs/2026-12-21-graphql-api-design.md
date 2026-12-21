# GraphQL API: design

**Status:** approved

## Intent

Offer the projects and tasks API over GraphQL, beside REST and on the same service layer, and make nested data cheap:
the number of SQL queries must not grow with the number of projects returned. In development, a playground page lets
people read the schema and try requests.

**Requested:** `99designs/gqlgen`, a development playground, the existing service layer, new service methods where they
avoid N+1 queries, and approach A below. Everything else here is a proposal.

**Non-goals:** authentication, subscriptions, file uploads, cursor pagination, changes to REST behaviour, migrations.

## Approaches

- **A. Batch per request with a dataloader (chosen).** Works wherever a project or task appears, and with different
  filters in one query. Costs one dependency and about 1 ms of waiting per batch.
- **B. One combined `ListProjectsWithTasks` method.** No wait, but needs special cases for repeated fields and covers
  only one path.
- **C. One SQL statement that returns JSON.** Rejected: loses sqlc's typed rows and is hard to filter and maintain.

## Schema

Lives in `api/schema.graphql`.

```graphql
type Query {
  projects(q: String, status: ProjectStatus, limit: Int! = 20, offset: Int! = 0): ProjectPage!
  project(id: UUID!): Project              # null when it does not exist
  task(projectId: UUID!, id: UUID!): Task  # null when it does not exist
}

type Mutation {
  createProject(input: CreateProjectInput!): Project!
  updateProject(id: UUID!, input: UpdateProjectInput!): Project!
  deleteProject(id: UUID!): UUID!          # the deleted id; also deletes its tasks
  createTask(projectId: UUID!, input: CreateTaskInput!): Task!
  updateTask(projectId: UUID!, id: UUID!, input: UpdateTaskInput!): Task!
  deleteTask(projectId: UUID!, id: UUID!): UUID!
}

type Project {
  id: UUID!  name: String!  description: String!  status: ProjectStatus!
  createdAt: Time!  updatedAt: Time!
  tasks(q: String, status: TaskStatus, overdue: Boolean, limit: Int! = 20, offset: Int! = 0): TaskPage!
}

type Task {
  id: UUID!  description: String!  dueDate: Date  status: TaskStatus!  overdue: Boolean!
  createdAt: Time!  updatedAt: Time!
  project: Project!
}

type ProjectPage { items: [Project!]!  total: Int!  limit: Int!  offset: Int! }
type TaskPage    { items: [Task!]!     total: Int!  limit: Int!  offset: Int! }

enum ProjectStatus { PENDING COMPLETED }
enum TaskStatus    { OPEN IN_PROGRESS DONE }
```

- Input fields match the REST bodies. In updates, a field that is left out keeps its value, `dueDate: null` clears the
  date, and `null` for any other field is an error, as in REST.
- Tasks are addressed by project and task id, as in the service layer.

## Efficiency

| Request | SQL queries |
|---|---|
| `projects { items { name } }` | 1 |
| the same with `tasks { items }` for every project | 2 |
| the same with both `total` fields | 4 |
| `project` of every task in a list | 1 more, whatever the length |

- New service methods: list tasks for many projects, count tasks for many projects, and get many projects by id. They
  apply the same validation and limits as the single versions.
- The list query uses a lateral join, so `limit` and `offset` apply to each project and the existing index on
  `(project_id, created_at DESC, id DESC)` serves it.
- Counts run only when `total` is requested. The service gets separate list and count methods, and the existing
  `ListProjects` and `ListTasks`, which REST uses, keep returning both.
- `tasks` fields with different arguments form separate batches.
- Loaded data is never shared between requests, and a mutation never sees data loaded before it in the same request.

## Serving

- `POST /graphql`, JSON only, on the same server. It gets the existing logging, 1 MiB body limit and request timeout.
- `GET /playground` exists only when the new setting `DEBUG` is true. `DEBUG` is a general switch for development
  features, so later ones can use it too. It defaults to false and is true in `.env.example`. It also controls
  introspection and the "did you mean" hints in errors, which would otherwise reveal the schema in production. An
  existing `.env` needs the line added by hand. It is unrelated to `DEBUG_PORT`, the port for the Go debugger.
- The playground page is the one that ships with gqlgen. It loads GraphiQL from a public CDN, so the browser needs
  internet access.

**Complexity limit: 10,000 per request**, with gqlgen's `FixedComplexityLimit`. A field costs 1, and a list costs its
`limit` times what is selected in it. 100 projects with 10 tasks each is accepted, and 100 projects with 100 full tasks
each is refused before any SQL runs. In gqlgen v0.17.98, nested fragments make the calculation take exponential time
(gqlgen #4420). The fix is merged but not released, so gqlgen must be updated before untrusted people can reach the API.

Requests are also limited to 2,000 tokens, because validation takes time that grows with the square of their length.

## Errors

Errors carry `extensions.code` with the same codes as REST (`bad_request`, `not_found`, `project_name_taken`,
`validation_failed`, `unavailable`, `internal_error`). Errors that gqlgen itself makes, such as
for a syntax error, keep its codes. Validation errors also have `extensions.fields`. Unexpected errors and panics are
logged, and clients see only a generic message.

## Structure

- `internal/graphql`: gqlgen output, resolvers, loaders, error mapping. It imports `internal/service`, never
  `internal/db` or `internal/rest`.
- `cmd/api/main.go` mounts it on the existing Echo server.
- `make generate` also runs gqlgen, pinned to the version in `go.mod`.
- README and `httpclient/` get GraphQL sections.

## Tests

- Unit: error mapping, null handling in updates, request length, and playground and introspection with `DEBUG` on and off.
- Integration, on Postgres: every operation, limits and filters applied per project, stale data after a mutation, and
  the SQL query counts in the table above, compared for few and many projects so an N+1 cannot return unnoticed.
- The existing REST tests pass unchanged.

## Left to the builder

File layout inside `internal/graphql`, method names, and how batches are keyed.
