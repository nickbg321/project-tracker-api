# Projects and Tasks API: design

**Intent:** a small, spec-first Go REST service for managing projects and their tasks.

**Requested:** Echo, oapi-codegen with an OpenAPI spec, sqlc, Postgres, a validator package,
a Docker Compose dev setup, and a separate distroless production image.

## Approaches

- **Overdue calculated on read (chosen).** Status holds progress; `overdue` is derived. Always correct.
- **Overdue as a stored status.** Needs a background job, goes stale between runs, and hides whether work had started.

## Behaviour

Items marked † are the author's calls and were not in the design shown in chat.

- `GET, POST /projects`; `GET, PATCH, DELETE /projects/{projectId}`
- `GET, POST /projects/{projectId}/tasks`; `GET, PATCH, DELETE /projects/{projectId}/tasks/{taskId}`
- `PATCH` changes only the fields sent; `"dueDate": null` clears a due date.
- `GET /health`: 200 when the database is reachable, 503 when it is not.
- **Project:** `id`, `name` (1-200, trimmed; unique ignoring case, otherwise 409), `description` (0-5000, default empty), `createdAt`, `updatedAt`.
- **Task:** `id`, `projectId`, `description` (1-5000), `dueDate` (optional, `YYYY-MM-DD`),
  `status` (`open` default, `in_progress`, `done`), `overdue` (read-only), `createdAt`, `updatedAt`.
- `overdue` = due date before today in UTC and status is not `done`. Due today is not overdue.
- Lists return `{items, total, limit, offset}`; `limit` 1-100 (default 20), `offset` from 0. Newest first.
- Tasks filter by `status` and, †, by `overdue`.
- Errors are `{code, message, fields?: [{field, message}]}`: 400 malformed, 422 failed validation,
  404 missing, 408 body too slow, 503 database unreachable or too slow, 500 without internal details.
- Deleting a project deletes its tasks.

## Technical

- Echo v5, pgx v5, goose migrations embedded in the binary, go-playground/validator v10.
- Validation and other rules live in `internal/service`, independent of the REST layer in `internal/rest`, so another
  API such as GraphQL can reuse them.
- Subcommands: `serve` (default) and `migrate`. Production migrates as an explicit deploy step;
  the dev setup migrates before serving.
- Everything runs through Docker; Go is not needed on the host.

**Non-goals:** authentication, users, frontend, CI, deployment manifests.
