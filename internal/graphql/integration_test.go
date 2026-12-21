//go:build integration

package graphql_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"projects-and-tasks-api/internal/db"
	"projects-and-tasks-api/internal/dbtest"
	"projects-and-tasks-api/internal/graphql"
	"projects-and-tasks-api/internal/service"
)

// queryCounter counts the SQL statements that reach the database.
type queryCounter struct{ n atomic.Int64 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}

func (*queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// serve returns the API on store. Batches wait long enough that a slow machine
// cannot split them.
func serve(store service.Store) http.Handler {
	return graphql.NewHandler(service.New(store), graphql.Options{
		Log: slog.New(slog.DiscardHandler), BatchWait: 50 * time.Millisecond,
	})
}

// data runs a query that must succeed and returns its data as plain JSON values.
func data(t *testing.T, h http.Handler, query string) map[string]any {
	t.Helper()
	r := run(t, h, query, nil)
	if len(r.Errors) > 0 {
		t.Fatalf("%s: %+v", query, r.Errors)
	}
	var v map[string]any
	if err := json.Unmarshal(r.Data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func expectJSON(t *testing.T, got any, want string) {
	t.Helper()
	var w any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, w) {
		text, _ := json.Marshal(got)
		t.Errorf("got  %s\nwant %s", text, want)
	}
}

func createProject(t *testing.T, store service.Store, name string, tasks ...service.TaskInput) (service.Project, []service.Task) {
	t.Helper()
	ctx, svc := context.Background(), service.New(store)
	p, err := svc.CreateProject(ctx, service.ProjectInput{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	var created []service.Task
	for _, in := range tasks {
		task, err := svc.CreateTask(ctx, p.ID, in)
		if err != nil {
			t.Fatal(err)
		}
		created = append(created, task)
	}
	return p, created
}

func withStatus(description string, status service.Status) service.TaskInput {
	return service.TaskInput{Description: description, Status: &status}
}

func TestQueryCounts(t *testing.T) {
	counter := &queryCounter{}
	store := dbtest.NewStore(t, counter)
	h := serve(store)
	created := 0
	for _, projects := range []int{3, 30} {
		for ; created < projects; created++ {
			createProject(t, store, fmt.Sprint("P", created), withStatus("a", service.StatusOpen), withStatus("b", service.StatusOpen))
		}
		for query, want := range map[string]int64{
			`{ projects(limit: 100) { items { name } } }`:                                                       1,
			`{ projects(limit: 100) { items { name tasks { items { id } } } } }`:                                2,
			`{ projects(limit: 100) { total items { name tasks { total items { id } } } } }`:                    4,
			`{ projects(limit: 100) { items { tasks { items { project { name } } } } } }`:                       3,
			`{ projects(limit: 100) { items { a: tasks { total } b: tasks(limit: 1, offset: 1) { total } } } }`: 2,
		} {
			before := counter.n.Load()
			got := data(t, h, query)
			if n := counter.n.Load() - before; n != want {
				t.Errorf("%d projects: %s ran %d SQL queries, want %d", projects, query, n, want)
			}
			if n := len(got["projects"].(map[string]any)["items"].([]any)); n != projects {
				t.Errorf("got %d projects, want %d", n, projects)
			}
		}
	}
}

func TestNestedTasks(t *testing.T) {
	store := dbtest.NewStore(t, nil)
	createProject(t, store, "A", withStatus("a1", service.StatusOpen), withStatus("a2", service.StatusOpen))
	createProject(t, store, "B", withStatus("b1", service.StatusOpen))
	createProject(t, store, "C")
	expectJSON(t, data(t, serve(store), `{ projects { items { name tasks(limit: 1) { total limit offset items { description project { name } } } } } }`),
		`{"projects": {"items": [
			{"name": "C", "tasks": {"total": 0, "limit": 1, "offset": 0, "items": []}},
			{"name": "B", "tasks": {"total": 1, "limit": 1, "offset": 0, "items": [{"description": "b1", "project": {"name": "B"}}]}},
			{"name": "A", "tasks": {"total": 2, "limit": 1, "offset": 0, "items": [{"description": "a2", "project": {"name": "A"}}]}}
		]}}`)
}

func TestAliases(t *testing.T) {
	store := dbtest.NewStore(t, nil)
	createProject(t, store, "A", withStatus("a1", service.StatusOpen), withStatus("a2", service.StatusDone))
	createProject(t, store, "B", withStatus("b1", service.StatusDone))
	expectJSON(t, data(t, serve(store), `{ projects { items {
			open: tasks(status: OPEN) { total items { description } }
			done: tasks(status: DONE) { total items { description } }
			found: tasks(q: "A1") { total }
			late: tasks(overdue: true) { total }
			onTime: tasks(overdue: false) { total }
		} } }`),
		`{"projects": {"items": [
			{"open": {"total": 0, "items": []}, "done": {"total": 1, "items": [{"description": "b1"}]},
			 "found": {"total": 0}, "late": {"total": 0}, "onTime": {"total": 1}},
			{"open": {"total": 1, "items": [{"description": "a1"}]}, "done": {"total": 1, "items": [{"description": "a2"}]},
			 "found": {"total": 1}, "late": {"total": 0}, "onTime": {"total": 2}}
		]}}`)
}

// lostTasksStore loses the database when it lists the tasks of many projects.
type lostTasksStore struct{ service.Store }

func (lostTasksStore) ListTasksOfProjects(context.Context, db.ListTasksOfProjectsParams) ([]db.ListTasksOfProjectsRow, error) {
	return nil, fmt.Errorf("secret: %w", context.DeadlineExceeded)
}

func TestNestedBatchFailure(t *testing.T) {
	store := dbtest.NewStore(t, nil)
	createProject(t, store, "A")
	createProject(t, store, "B")
	r := run(t, serve(lostTasksStore{store}), `{ projects { items { tasks { items { id } } } } }`, nil)
	if len(r.Errors) == 0 {
		t.Fatalf("no errors; data: %s", r.Data)
	}
	for _, e := range r.Errors {
		if e.Extensions.Code != "unavailable" || strings.Contains(e.Message, "secret") {
			t.Errorf("got %+v", e)
		}
	}
}

func TestQueries(t *testing.T) {
	store := dbtest.NewStore(t, nil)
	h := serve(store)
	due := time.Date(2020, 2, 29, 0, 0, 0, 0, time.UTC)
	site, tasks := createProject(t, store, "Website", service.TaskInput{Description: "Write copy", DueDate: &due})
	office, _ := createProject(t, store, "Office move", withStatus("Pack", service.StatusDone))

	expectJSON(t, data(t, h, `{ projects(limit: 1, offset: 1) { total limit offset items { name } } }`),
		`{"projects": {"total": 2, "limit": 1, "offset": 1, "items": [{"name": "Website"}]}}`)
	expectJSON(t, data(t, h, `{ projects { limit offset } }`), `{"projects": {"limit": 20, "offset": 0}}`)
	expectJSON(t, data(t, h, `{ projects(q: "OFFICE") { total items { name } } }`), `{"projects": {"total": 1, "items": [{"name": "Office move"}]}}`)
	expectJSON(t, data(t, h, `{ projects(status: COMPLETED) { total items { name status } } }`),
		`{"projects": {"total": 1, "items": [{"name": "Office move", "status": "COMPLETED"}]}}`)

	timestamp := func(at time.Time) string { return at.Format(time.RFC3339Nano) }
	expectJSON(t, data(t, h, fmt.Sprintf(`{ project(id: %q) { id name description status createdAt updatedAt } }`, site.ID)),
		fmt.Sprintf(`{"project": {"id": %q, "name": "Website", "description": "", "status": "PENDING", "createdAt": %q, "updatedAt": %q}}`,
			site.ID, timestamp(site.CreatedAt), timestamp(site.UpdatedAt)))
	task := tasks[0]
	expectJSON(t, data(t, h, fmt.Sprintf(`{ task(projectId: %q, id: %q) { id description dueDate status overdue createdAt updatedAt project { name } } }`, site.ID, task.ID)),
		fmt.Sprintf(`{"task": {"id": %q, "description": "Write copy", "dueDate": "2020-02-29", "status": "OPEN", "overdue": true,
			"createdAt": %q, "updatedAt": %q, "project": {"name": "Website"}}}`, task.ID, timestamp(task.CreatedAt), timestamp(task.UpdatedAt)))
	expectJSON(t, data(t, h, fmt.Sprintf(`{ task(projectId: %q, id: %q) { id } }`, office.ID, task.ID)), `{"task": null}`)
}

func TestMutations(t *testing.T) {
	store := dbtest.NewStore(t, nil)
	h := serve(store)
	id := func(result any) string { return result.(map[string]any)["id"].(string) }

	created := data(t, h, `mutation { createProject(input: {name: " Site ", description: "New"}) { id name description status } }`)["createProject"]
	project := id(created)
	expectJSON(t, created, fmt.Sprintf(`{"id": %q, "name": "Site", "description": "New", "status": "PENDING"}`, project))
	expectJSON(t, data(t, h, fmt.Sprintf(`mutation { updateProject(id: %q, input: {name: "Shop"}) { name description } }`, project)),
		`{"updateProject": {"name": "Shop", "description": "New"}}`)
	expectJSON(t, data(t, h, fmt.Sprintf(`mutation { updateProject(id: %q, input: {}) { name description } }`, project)),
		`{"updateProject": {"name": "Shop", "description": "New"}}`)

	created = data(t, h, fmt.Sprintf(`mutation { createTask(projectId: %q, input: {description: "Write"}) { id description dueDate status project { name } } }`, project))["createTask"]
	task := id(created)
	expectJSON(t, created, fmt.Sprintf(`{"id": %q, "description": "Write", "dueDate": null, "status": "OPEN", "project": {"name": "Shop"}}`, task))
	for _, step := range []struct{ input, want string }{
		{`{dueDate: "2027-01-31", status: IN_PROGRESS}`, `{"description": "Write", "dueDate": "2027-01-31", "status": "IN_PROGRESS"}`},
		{`{}`, `{"description": "Write", "dueDate": "2027-01-31", "status": "IN_PROGRESS"}`},
		{`{description: "Edit"}`, `{"description": "Edit", "dueDate": "2027-01-31", "status": "IN_PROGRESS"}`},
		{`{dueDate: null}`, `{"description": "Edit", "dueDate": null, "status": "IN_PROGRESS"}`},
	} {
		got := data(t, h, fmt.Sprintf(`mutation { updateTask(projectId: %q, id: %q, input: %s) { description dueDate status } }`, project, task, step.input))
		expectJSON(t, got["updateTask"], step.want)
	}

	expectJSON(t, data(t, h, fmt.Sprintf(`mutation { deleteTask(projectId: %q, id: %q) }`, project, task)), fmt.Sprintf(`{"deleteTask": %q}`, task))
	expectJSON(t, data(t, h, fmt.Sprintf(`mutation { deleteProject(id: %q) }`, project)), fmt.Sprintf(`{"deleteProject": %q}`, project))
	expectJSON(t, data(t, h, `{ projects { total } }`), `{"projects": {"total": 0}}`)
}

func TestMutationErrors(t *testing.T) {
	store := dbtest.NewStore(t, nil)
	h := serve(store)
	site, _ := createProject(t, store, "Site")
	for query, code := range map[string]string{
		`mutation { createProject(input: {name: "SITE"}) { id } }`:                                                       "project_name_taken",
		`mutation { createProject(input: {name: " "}) { id } }`:                                                          "validation_failed",
		fmt.Sprintf(`mutation { updateProject(id: %q, input: {name: "x"}) { id } }`, taskID):                             "not_found",
		fmt.Sprintf(`mutation { deleteProject(id: %q) }`, taskID):                                                        "not_found",
		fmt.Sprintf(`mutation { createTask(projectId: %q, input: {description: "x"}) { id } }`, taskID):                  "not_found",
		fmt.Sprintf(`mutation { updateTask(projectId: %q, id: %q, input: {description: "x"}) { id } }`, site.ID, taskID): "not_found",
		fmt.Sprintf(`mutation { deleteTask(projectId: %q, id: %q) }`, site.ID, taskID):                                   "not_found",
	} {
		t.Log(query)
		expectError(t, run(t, h, query, nil), code)
	}
}

func TestMutationsSeeNewData(t *testing.T) {
	store := dbtest.NewStore(t, nil)
	h := serve(store)
	p, _ := createProject(t, store, "P")
	expectJSON(t, data(t, h, fmt.Sprintf(`mutation {
			a: createTask(projectId: %[1]q, input: {description: "a"}) { project { tasks { total } } }
			b: createTask(projectId: %[1]q, input: {description: "b"}) { project { tasks { total } } }
		}`, p.ID)),
		`{"a": {"project": {"tasks": {"total": 1}}}, "b": {"project": {"tasks": {"total": 2}}}}`)

	q, tasks := createProject(t, store, "Q", withStatus("only", service.StatusOpen))
	expectJSON(t, data(t, h, fmt.Sprintf(`mutation {
			done: updateTask(projectId: %[1]q, id: %[2]q, input: {status: DONE}) { project { status } }
			open: updateTask(projectId: %[1]q, id: %[2]q, input: {status: OPEN}) { project { status } }
		}`, q.ID, tasks[0].ID)),
		`{"done": {"project": {"status": "COMPLETED"}}, "open": {"project": {"status": "PENDING"}}}`)
}
