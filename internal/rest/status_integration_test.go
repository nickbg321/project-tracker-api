//go:build integration

package rest_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/pressly/goose/v3"

	sqlfiles "github.com/nickbg321/project-tracker-api/db"
	"github.com/nickbg321/project-tracker-api/internal/db"
	"github.com/nickbg321/project-tracker-api/internal/rest/api"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

func TestProjectStatus(t *testing.T) {
	h := newAPI(t)
	p := createProject(t, h, "P")
	path := "/api/projects/" + p.Id.String()
	expect := func(step string, want api.ProjectStatus) {
		t.Helper()
		got := decode[api.Project](t, do(t, h, "GET", path, ""), 200)
		list := decode[api.ProjectList](t, do(t, h, "GET", "/api/projects", ""), 200)
		if got.Status != want || list.Items[0].Status != want || !got.UpdatedAt.Equal(p.UpdatedAt) {
			t.Errorf("%s: got %+v, listed %s, want %s", step, got, list.Items[0].Status, want)
		}
	}
	patch := func(task api.Task, body string) {
		t.Helper()
		decode[api.Task](t, do(t, h, "PATCH", taskPath(task), body), 200)
	}
	remove := func(task api.Task) {
		t.Helper()
		if rec := do(t, h, "DELETE", taskPath(task), ""); rec.Code != 204 {
			t.Fatalf("delete: %d %s", rec.Code, rec.Body)
		}
	}

	if p.Status != api.Pending {
		t.Errorf("created as %q", p.Status)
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

// Without a lock, each request would miss the other's change and leave the
// project pending.
func TestProjectStatusWithSimultaneousChanges(t *testing.T) {
	h := newAPI(t)
	for round := range 20 {
		p := createProject(t, h, fmt.Sprint("P", round))
		tasks := []api.Task{createTask(t, h, p, `{"description":"a"}`), createTask(t, h, p, `{"description":"b"}`)}
		answers := make([]*httptest.ResponseRecorder, len(tasks))
		var wg sync.WaitGroup
		for i, task := range tasks {
			wg.Go(func() { answers[i] = do(t, h, "PATCH", taskPath(task), `{"status":"done"}`) })
		}
		wg.Wait()
		for _, rec := range answers {
			decode[api.Task](t, rec, 200)
		}
		if got := decode[api.Project](t, do(t, h, "GET", "/api/projects/"+p.Id.String(), ""), 200); got.Status != api.Completed {
			t.Fatalf("round %d: status = %s, want completed", round, got.Status)
		}
	}
}

// brokenStatusStore cannot save the status of a project.
type brokenStatusStore struct{ service.Store }

func (s brokenStatusStore) InTx(ctx context.Context, fn func(db.Querier) error) error {
	return s.Store.InTx(ctx, func(q db.Querier) error { return fn(brokenStatusQuerier{q}) })
}

type brokenStatusQuerier struct{ db.Querier }

func (brokenStatusQuerier) SetProjectStatus(context.Context, db.SetProjectStatusParams) error {
	return errors.New("boom")
}

func TestFailedStatusUpdateKeepsTaskUnchanged(t *testing.T) {
	h := newHandler(brokenStatusStore{newStore(t)})
	task := createTask(t, h, createProject(t, h, "P"), `{"description":"t"}`)
	decode[api.Error](t, do(t, h, "PATCH", taskPath(task), `{"status":"done"}`), 500)
	if got := decode[api.Task](t, do(t, h, "GET", taskPath(task), ""), 200); got.Status != api.Open {
		t.Errorf("status = %s, want the change undone", got.Status)
	}
}

func TestProjectStatusFilter(t *testing.T) {
	h := newAPI(t)
	createTask(t, h, createProject(t, h, "Web done"), `{"description":"t","status":"done"}`)
	createTask(t, h, createProject(t, h, "Web open"), `{"description":"t"}`)
	createProject(t, h, "Empty")
	createTask(t, h, createProject(t, h, "Shop done"), `{"description":"t","status":"done"}`)

	for _, tt := range []struct {
		query string
		want  []string
		total int64
	}{
		{"", []string{"Shop done", "Empty", "Web open", "Web done"}, 4},
		{"?status=completed", []string{"Shop done", "Web done"}, 2},
		{"?status=pending", []string{"Empty", "Web open"}, 2},
		{"?status=completed&q=web", []string{"Web done"}, 1},
		{"?status=pending&q=shop", []string{}, 0},
		{"?status=completed&limit=1&offset=1", []string{"Web done"}, 2},
	} {
		list := decode[api.ProjectList](t, do(t, h, "GET", "/api/projects"+tt.query, ""), 200)
		got := []string{}
		for _, item := range list.Items {
			got = append(got, item.Name)
		}
		if !slices.Equal(got, tt.want) || list.Total != tt.total {
			t.Errorf("%q: got %q (total %d), want %q (total %d)", tt.query, got, list.Total, tt.want, tt.total)
		}
	}
}

func TestStatusMigration(t *testing.T) {
	ctx := t.Context()
	conn, err := sql.Open("pgx", newDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	files, err := fs.Sub(sqlfiles.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, files)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := provider.UpTo(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO projects (name) VALUES ('empty'), ('mixed'), ('finished');
		INSERT INTO tasks (project_id, description, status)
		SELECT id, 't', 'done' FROM projects WHERE name <> 'empty'
		UNION ALL SELECT id, 't', 'open' FROM projects WHERE name = 'mixed'`); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 3); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"empty": "pending", "mixed": "pending", "finished": "completed"} {
		var got string
		if err := conn.QueryRowContext(ctx, "SELECT status FROM projects WHERE name = $1", name).Scan(&got); err != nil || got != want {
			t.Errorf("%s: status = %q, err = %v, want %s", name, got, err, want)
		}
	}

	if _, err := provider.DownTo(ctx, 2); err != nil {
		t.Fatal(err)
	}
	var columns int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'projects' AND column_name = 'status'`).Scan(&columns); err != nil || columns != 0 {
		t.Errorf("status columns after going back = %d, err = %v", columns, err)
	}
}
