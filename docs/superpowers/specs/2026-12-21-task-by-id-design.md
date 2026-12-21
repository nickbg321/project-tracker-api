# Tasks by id alone: design

**Status:** approved in chat, 2026-12-21. Items marked † are the author's calls.

**Intent:** a task's id is unique, so callers should not need its project's id as well. Requiring both came from the
REST paths and leaked into the service and GraphQL.

**Non-goals:** changes to the REST contract, migrations, moving tasks between projects.

## Approaches

1. **The service finds tasks by id; REST checks its own path (chosen).** Costs one more primary key lookup for each
   REST `PATCH` and `DELETE`.
2. **An optional project id in the service.** No extra lookup, but keeps a REST concern in the service.
3. **GraphQL looks up the project and calls the existing methods.** Smallest change, but an extra query for every
   GraphQL change, and the service keeps an argument it does not need.

## Design

- **GraphQL:** `task(id)`, `updateTask(id, input)` and `deleteTask(id)`. `createTask` keeps `projectId`. This breaks
  clients that send `projectId` to the other three; there is no deprecation period.
- **Service:** `GetTask`, `UpdateTask` and `DeleteTask` take only the task's id. Changes that can affect the project's
  status lock the task's project with one query that also finds it.
- **REST:** a task under the wrong project is still a 404, `task not found`. The handler compares the task's project with
  the path before changing anything. This is safe because tasks never move. An invalid `PATCH` is still a 422 even when
  the task does not exist, so the handler validates first†.

## Checks

The existing REST tests pass with their expectations unchanged, including the ones for a wrong project and for
simultaneous changes. GraphQL tests use the new arguments.
