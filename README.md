# Projects and Tasks API

A small REST and GraphQL API for projects and their tasks, written in Go with Echo, oapi-codegen, gqlgen, sqlc and
Postgres.

> **There is no authentication.** Anyone who can reach the API can read and change everything.

## Quick start

You need Docker and `make`, but not Go.

```sh
make dev     # API on http://localhost:8080, reloads when you edit Go or SQL files or the contract; debugger on port 2345
             # REST API docs on http://localhost:8080/api
             # GraphQL playground on http://localhost:8080/graphql
make test    # unit and integration tests; uses its own throwaway Postgres
make help    # everything else
```

Local settings live in `.env`, which `make dev` creates from [`.env.example`](.env.example) the first time. Git
ignores it. If a port is taken, change `PORT` or `POSTGRES_PORT` there and run `make dev` again. If your `.env` is older
than the GraphQL API, add `DEBUG=true` to it to get the docs and the playground.

```sh
curl localhost:8080/api/projects -H 'Content-Type: application/json' \
  -d '{"name": "Website relaunch", "description": "New marketing site"}'

curl localhost:8080/api/projects/$PROJECT_ID/tasks -H 'Content-Type: application/json' \
  -d '{"description": "Write copy", "dueDate": "2027-01-31"}'

curl "localhost:8080/api/projects/$PROJECT_ID/tasks?overdue=true"
```

There are also ready-made requests for the JetBrains HTTP client, in [`httpclient/rest/`](httpclient/rest) and
[`httpclient/graphql/`](httpclient/graphql). Select the `local` environment to run them. If you change `PORT` in `.env`,
change `host` in `httpclient/http-client.env.json` too.

### Sample data

`make seed` fills the dev database with 20,000 projects and about 215,000 tasks. Most projects have up to 10 tasks, some
have none and a few have more than 100. It works whether or not `make dev` is running.

Each project is one of 12 types, such as a website redesign or an office move, and its description and tasks match that
type. The texts are at the top of [`db/fixtures/dev.sql`](db/fixtures/dev.sql). After changing them, empty the database
before seeding again, because existing projects keep their old texts.

Running it again adds nothing, and never touches data you created yourself. Use `make seed PROJECTS=50000` for more.
To empty the dev database completely, including your own data, run `docker compose down --volumes`.

## REST API

The full contract is [`api/openapi.yaml`](api/openapi.yaml).

With `DEBUG=true`, <http://localhost:8080/api> shows the contract in Swagger UI and lets you try requests. The contract
itself is at `/api/openapi.yaml`. Without `DEBUG`, both return 404.

| Path | Methods |
|---|---|
| `/api/projects` | `GET` (search: `q`; filter: `status`), `POST` |
| `/api/projects/{projectId}` | `GET`, `PATCH`, `DELETE` (also deletes its tasks) |
| `/api/projects/{projectId}/tasks` | `GET` (search: `q`; filters: `status`, `overdue`), `POST` |
| `/api/projects/{projectId}/tasks/{taskId}` | `GET`, `PATCH`, `DELETE` |

- A project's `status` is `completed` when it has tasks and all of them are done, otherwise `pending`. The API updates
  it whenever tasks change. Changing tasks with SQL by hand does not.
- A task's `status` is `open`, `in_progress` or `done`. `overdue` is calculated: the due date is before today in UTC and
  the task is not done.
- Project names are unique, ignoring case, and lose any surrounding white space. A name that is taken gets a 409
  with the code `project_name_taken`.
- `PATCH` changes only the fields you send. Send `"dueDate": null` to clear a due date.
- Field names are case-sensitive. Unknown or repeated fields, and `null` for any other field, are rejected.
- `q` finds text anywhere in a project's name or description, or in a task's description, ignoring case. The text is
  matched as one phrase, so `web launch` does not find "Website relaunch".
- Lists take `limit` (1-100, default 20) and `offset`.

## Health and readiness checks

- `GET /health` returns 200 while the server is running. It does not check the database.
- `GET /ready` returns 200, or 503 when the database is unreachable.

They are not part of the REST API, so they have no `/api` prefix and are not in the contract.

## GraphQL API

`POST /graphql` offers the same operations with the same rules. The contract is
[`api/schema.graphql`](api/schema.graphql).

With `DEBUG=true`, <http://localhost:8080/graphql> shows the schema and lets you try requests. The page loads its
scripts from a public CDN, so your browser needs internet access. Without `DEBUG`, there is no playground and clients
cannot read the schema from the API.

```graphql
{
  projects(status: PENDING, limit: 10) {
    total
    items {
      name
      tasks(overdue: true, limit: 5) {
        total
        items { description dueDate }
      }
    }
  }
}
```

- Nested data is loaded in batches: this request runs 4 SQL queries, however many projects it returns. Each `total` is
  a query of its own, which only runs when you ask for it.
- In a nested list, `limit` and `offset` apply to each project.
- `project` and `task` return `null` when there is no such project or task. Mutations return an error.
- In updates, fields you leave out keep their value. `dueDate: null` clears the date.
- Errors have the same codes as in REST, in `extensions.code`, and `extensions.fields` lists the values that are not
  allowed. The HTTP status is usually 200 even then.
- A request may have up to 2,000 tokens (names and symbols), which is far more than a query written by hand.
- A request may have a complexity of up to 10,000, or it fails with `COMPLEXITY_LIMIT_EXCEEDED`. Each field counts as 1,
  and everything selected in a list counts `limit` times. 100 projects with 10 tasks each is fine, 100 with 100 is not.
- **Before opening the API to people you do not trust**, update gqlgen to a release after v0.17.98. Until then, a small
  request with nested fragments can keep a CPU core busy for hours
  ([gqlgen #4420](https://github.com/99designs/gqlgen/issues/4420)).

## Debugging

`make dev` always runs the API under [Delve](https://github.com/go-delve/delve), listening on `localhost:2345`
(`DEBUG_PORT` in `.env`). It starts normally and does not wait for a debugger.

- **GoLand:** add a **Go Remote** run configuration with host `localhost` and port `2345`, choose to leave the process
  running on disconnect, and start it with Debug.
- **VS Code:** use an `attach` configuration with `"mode": "remote"`, `"port": 2345` and a `substitutePath` from
  `${workspaceFolder}` to `/src`.

Saving a Go or SQL file restarts the API, which ends the debug session, so attach again afterwards. Tests do not run
under Delve.

## Structure

```
internal/server    startup and shutdown
internal/router    routes, middleware, API docs, health and readiness checks
internal/rest      HTTP: routes, JSON, status codes
internal/graphql   GraphQL: resolvers, batching, limits
internal/service   rules: validation, defaults, what counts as not found
internal/db        SQL, generated by sqlc
```

The two APIs sit side by side and share the rules in `internal/service`, which does not know about HTTP. Each layer only
uses the one below it.

## Making changes

- **REST API:** edit `api/openapi.yaml`, then `make generate`.
- **GraphQL API:** edit `api/schema.graphql`, then `make generate`, which adds a stub for each new resolver to
  `internal/graphql/schema.resolvers.go`. Set new fields of projects and tasks in `internal/graphql/convert.go`, or they
  stay empty. If a new nested field queries the database, load it through
  `internal/graphql/loaders.go`. If it is a list, add it to `internal/graphql/complexity.go`.
- **Rules:** validation, defaults and other behaviour are in `internal/service`. If you change a limit there, change it
  in `api/openapi.yaml` and `api/schema.graphql` too.
- **Queries:** edit `db/queries/`, then `make generate`.
- **Schema:** add a file to `db/migrations/`, numbered one higher than the last one there, then `make generate`.

Never edit `internal/rest/api/api.gen.go`, `internal/graphql/generated.go`, `internal/graphql/model/models.gen.go` or
`internal/db/` by hand.

## Production

`make image` builds a distroless image from `Dockerfile` (development uses `Dockerfile.dev`) that runs as a non-root user. Set the tag with `IMAGE=registry/name:tag`.

Settings come from environment variables, defined in `internal/config/config.go`:

| Variable | |
|---|---|
| `DATABASE_URL` | Required, for example `postgres://user:pass@host:5432/db?sslmode=verify-full` |
| `PORT` | Defaults to `8080` |
| `REQUEST_TIMEOUT` | Defaults to `10s`. A request that takes longer gets a 503, or a 408 if its body is still arriving about 5s later |
| `DEBUG` | Defaults to `false`. Turns on development features, such as the REST API docs and the GraphQL playground. Leave it off in production |

The database user that runs the migrations must be allowed to create the `pg_trgm` extension, which search uses. It
ships with Postgres.

The service does not migrate on startup. The image also contains a separate `/migrate` binary; run it on each deploy,
before starting the new version:

```sh
docker run --rm -e DATABASE_URL="$DATABASE_URL" --entrypoint /migrate project-tracker-api
docker run -d -p 8080:8080 -e DATABASE_URL="$DATABASE_URL" project-tracker-api
```

Stop the old version before running migration `00003`, which adds the project status. The old version does not know
about the status, so tasks it changes after the migration would leave it wrong.
