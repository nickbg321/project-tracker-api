# Project status: design

Covers both `projects-and-tasks-api` and `projects-and-tasks-frontend`.
**Status:** approved in chat, 2026-12-21. Items marked † are the author's calls.

**Intent:** see whether a project is finished, and filter the project list by that. A project is `completed` when all
of its tasks are done, otherwise `pending`.

**Non-goals:** setting the status by hand, more statuses, sorting by status, showing task counts or progress.

## Approaches

1. **Stored column on projects (chosen by the user).** Cheap to read and filter. Every task change has to keep it right.
2. **Calculated on read**, like `overdue`. Cannot go stale and needs no migration, but every read looks at the tasks:
   about 20-55 ms per query with 20,000 projects and 215,000 tasks.

What keeps the column right:

1. **The service, in a transaction with each task change (chosen by the user).** The rule lives in Go with the others.
   The service gets transactions, which it does not have today. Writes that bypass it have to set the status themselves.
2. **Database triggers on tasks.** They cover every write, but put the rule in SQL.

## Rules

- A project without tasks is `pending`†: nothing has been done yet.
- Adding a task that is not done, or reopening one, makes a completed project `pending` again.
- Deleting the last task that is not done makes the project `completed`, if done tasks remain. Deleting the last task
  of all makes it `pending`.
- A status change does not touch the project's `updatedAt`†, which stays the time of the last edit to the project.

## Service

- One Go function decides the status from two numbers: how many tasks a project has, and how many are not done.
- The store gets a way to run several queries in one transaction. Creating a task, deleting one, and changing a task's
  status each do this in one: lock the project, change the task, count, and save the project's status if it changed.
  If any step fails, none of it is kept.
- The project is locked before the change. Without this, two requests finishing a project's last two tasks at the same
  time would each miss the other, and leave it `pending`. Changes to tasks of different projects do not wait for each
  other.
- Task changes that leave the status out, such as a new description, work as they do now, without a transaction†.
- Errors stay the same: a missing project or task is still a 404 with the same text.

## Database

- Migration `00003` adds `projects.status text NOT NULL DEFAULT 'pending'`, limited to `pending` and `completed`, and
  an index on `(status, created_at DESC, id DESC)` for the filtered list†. The down migration removes both.
- The migration fills in the status of existing projects, and `make seed` sets it for the projects it adds. Both are
  SQL, so they repeat the rule; a comment in each points to the Go function.
- Changing tasks with SQL by hand does not update the status. The next change through the API that adds or deletes a
  task of that project, or sets a task's status, corrects it.

In production, stop the old version before running this migration. The old version does not know about the status, so
task changes it makes after the migration would leave it wrong. The README will say so.
In development, a running `make dev` applies the migration as soon as the file is saved.

## API

- `Project` gets a required, read-only `status`, in every response that returns a project. Sending `status` when
  creating or changing a project is rejected, as unknown fields already are.
- `GET /projects` takes an optional `status`, combined with `q`, `limit` and `offset`. `total` counts the matches. An
  unknown value gets a 422, as for tasks.

## Frontend

```
[ Search projects…             ] [ Filter: Completed ]
Website relaunch   ✓ Completed            21 Dec 2026
Office move          Pending              20 Dec 2026
```

- A filter menu beside the search box: All, Pending, Completed. It looks and works like the one for tasks, and its
  button names the filter in effect.
- The filter lives in the URL as `status`. Changing it returns to page 1 and keeps `q`; searching and paging keep it.
- A status badge in each row, and beside the name on the project page†.
- Creating, changing or deleting a task reloads the project and drops the cached project lists, so neither shows an
  old status.
- No matches: "No projects match these filters" when a status is selected, otherwise the current texts.
- `openapi/openapi.yaml` is copied from the API again. That also brings in a few earlier API changes the copy lacks,
  such as the 408 responses; these only affect generated types.

## Checks

- API unit tests for the function that decides the status.
- API integration tests: each rule above, a failed change leaving nothing behind, filter with `q`, totals and paging, a 422 for an unknown value, two
  last tasks finished at the same time, and the migration filling in existing projects. Check the seed by hand.
- Frontend component tests: badge, filter, URL, paging, no matches, and the status refreshing after a task change. A
  step in the Playwright test.
- Update both READMEs and the HTTP client requests.
