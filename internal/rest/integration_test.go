//go:build integration

package rest_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"projects-and-tasks-api/internal/api"
	"projects-and-tasks-api/internal/dbmigrate"
	"projects-and-tasks-api/internal/service"
)

// newDatabase returns the URL of a new, empty database, so tests can run in
// parallel.
func newDatabase(t *testing.T) string {
	t.Helper()
	t.Parallel()
	ctx := context.Background()

	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Fatal("TEST_DATABASE_URL is not set; use make test-integration")
	}
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

// newStore returns a store on its own freshly migrated database.
func newStore(t *testing.T) service.Store {
	t.Helper()
	ctx, databaseURL := context.Background(), newDatabase(t)
	for range 2 { // the second run must be a harmless no-op
		if err := dbmigrate.Up(ctx, databaseURL); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return service.NewStore(pool)
}

// newAPI returns the API on its own freshly migrated database.
func newAPI(t *testing.T) http.Handler {
	t.Helper()
	return newHandler(newStore(t), nil)
}

func createProject(t *testing.T, h http.Handler, name string) api.Project {
	t.Helper()
	return decode[api.Project](t, do(t, h, "POST", "/projects", fmt.Sprintf(`{"name":%q}`, name)), 201)
}

func createTask(t *testing.T, h http.Handler, p api.Project, body string) api.Task {
	t.Helper()
	return decode[api.Task](t, do(t, h, "POST", "/projects/"+p.Id.String()+"/tasks", body), 201)
}

func taskPath(task api.Task) string {
	return "/projects/" + task.ProjectId.String() + "/tasks/" + task.Id.String()
}

func day(offset int) string {
	return time.Now().UTC().AddDate(0, 0, offset).Format(time.DateOnly)
}

func TestProjectLifecycle(t *testing.T) {
	h := newAPI(t)
	p := createProject(t, h, "First")
	path := "/projects/" + p.Id.String()

	if got := decode[api.Project](t, do(t, h, "GET", path, ""), 200); got.Name != "First" || got.Description != "" {
		t.Errorf("got %+v", got)
	}
	got := decode[api.Project](t, do(t, h, "PATCH", path, `{"name":"Second","description":"d"}`), 200)
	if got.Name != "Second" || got.Description != "d" || !got.UpdatedAt.After(p.UpdatedAt) || !got.CreatedAt.Equal(p.CreatedAt) {
		t.Errorf("after update: %+v, before: %+v", got, p)
	}
	if list := decode[api.ProjectList](t, do(t, h, "GET", "/projects", ""), 200); len(list.Items) != 1 || list.Items[0].Name != "Second" {
		t.Errorf("list = %+v", list)
	}
	if rec := do(t, h, "DELETE", path, ""); rec.Code != 204 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	for _, r := range []struct{ method, body string }{{"GET", ""}, {"DELETE", ""}, {"PATCH", `{"name":"x"}`}} {
		decode[api.Error](t, do(t, h, r.method, path, r.body), 404)
	}
}

func TestTaskLifecycle(t *testing.T) {
	h := newAPI(t)
	p := createProject(t, h, "P")
	task := createTask(t, h, p, `{"description":"write"}`)
	if task.Status != api.Open || task.ProjectId != p.Id || task.DueDate != nil {
		t.Errorf("defaults: %+v", task)
	}
	path := taskPath(task)
	got := decode[api.Task](t, do(t, h, "PATCH", path, `{"description":"rewrite","status":"in_progress","dueDate":"2030-01-31"}`), 200)
	if got.Description != "rewrite" || got.Status != api.InProgress || got.DueDate.String() != "2030-01-31" {
		t.Errorf("after update: %+v", got)
	}
	if rec := do(t, h, "DELETE", path, ""); rec.Code != 204 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	decode[api.Error](t, do(t, h, "GET", path, ""), 404)
	decode[api.Error](t, do(t, h, "PATCH", path, `{"description":"x"}`), 404)
}

func TestDeleteProjectDeletesTasks(t *testing.T) {
	h := newAPI(t)
	p := createProject(t, h, "P")
	task := createTask(t, h, p, `{"description":"t"}`)
	if rec := do(t, h, "DELETE", "/projects/"+p.Id.String(), ""); rec.Code != 204 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	decode[api.Error](t, do(t, h, "GET", taskPath(task), ""), 404)
}

func TestTasksOfMissingProject(t *testing.T) {
	h := newAPI(t)
	path := "/projects/" + projectID + "/tasks"
	decode[api.Error](t, do(t, h, "GET", path, ""), 404)
	decode[api.Error](t, do(t, h, "POST", path, `{"description":"t"}`), 404)
}

func TestOverdue(t *testing.T) {
	h := newAPI(t)
	p := createProject(t, h, "P")
	for _, tt := range []struct {
		due, status string
		want        bool
	}{
		{day(-1), "open", true},
		{day(-1), "in_progress", true},
		{day(-1), "done", false},
		{day(0), "open", false},
		{day(1), "open", false},
		{"", "open", false},
	} {
		body := fmt.Sprintf(`{"description":"t","status":%q}`, tt.status)
		if tt.due != "" {
			body = fmt.Sprintf(`{"description":"t","status":%q,"dueDate":%q}`, tt.status, tt.due)
		}
		created := createTask(t, h, p, body)
		path := taskPath(created)
		fetched := decode[api.Task](t, do(t, h, "GET", path, ""), 200)
		updated := decode[api.Task](t, do(t, h, "PATCH", path, body), 200)
		if created.Overdue != tt.want || fetched.Overdue != tt.want || updated.Overdue != tt.want {
			t.Errorf("due %q, %s: created %v, fetched %v, updated %v; want %v",
				tt.due, tt.status, created.Overdue, fetched.Overdue, updated.Overdue, tt.want)
		}
	}
}

func TestTaskFilters(t *testing.T) {
	h := newAPI(t)
	p := createProject(t, h, "P")
	createTask(t, h, createProject(t, h, "Other"), `{"description":"elsewhere","status":"done"}`)
	late := createTask(t, h, p, fmt.Sprintf(`{"description":"late","dueDate":%q}`, day(-1)))
	done := createTask(t, h, p, fmt.Sprintf(`{"description":"done","status":"done","dueDate":%q}`, day(-1)))
	plain := createTask(t, h, p, `{"description":"plain"}`)

	for query, want := range map[string][]uuid.UUID{
		"":                           {plain.Id, done.Id, late.Id},
		"?status=done":               {done.Id},
		"?status=in_progress":        {},
		"?overdue=true":              {late.Id},
		"?overdue=false":             {plain.Id, done.Id},
		"?status=open&overdue=false": {plain.Id},
	} {
		list := decode[api.TaskList](t, do(t, h, "GET", "/projects/"+p.Id.String()+"/tasks"+query, ""), 200)
		got := []uuid.UUID{}
		for _, item := range list.Items {
			got = append(got, item.Id)
		}
		if !slices.Equal(got, want) || list.Total != int64(len(want)) {
			t.Errorf("%q: got %v (total %d), want %v", query, got, list.Total, want)
		}
	}
}

func TestProjectSearch(t *testing.T) {
	h := newAPI(t)
	for _, body := range []string{
		`{"name":"Website relaunch","description":"New marketing site"}`,
		`{"name":"Billing","description":"Move the website invoices"}`,
		`{"name":"Save 50% now"}`,
		`{"name":"snake_case"}`,
		`{"name":"back\\slash"}`,
		`{"name":"Нов сайт"}`,
	} {
		decode[api.Project](t, do(t, h, "POST", "/projects", body), 201)
	}
	all := []string{"Нов сайт", `back\slash`, "snake_case", "Save 50% now", "Billing", "Website relaunch"}

	for q, want := range map[string][]string{
		"":                 all,
		"   ":              all,
		"relau":            {"Website relaunch"},
		"  RELAUNCH  ":     {"Website relaunch"},
		"website":          {"Billing", "Website relaunch"}, // description, then name
		"website relaunch": {"Website relaunch"},
		"relaunch website": {},
		"50%":              {"Save 50% now"},
		"5%w":              {},
		"e_c":              {"snake_case"},
		"_":                {"snake_case"},
		`\`:                {`back\slash`},
		"САЙТ":             {"Нов сайт"},
		"\xff":             {},
	} {
		list := decode[api.ProjectList](t, do(t, h, "GET", "/projects?q="+url.QueryEscape(q), ""), 200)
		got := []string{}
		for _, item := range list.Items {
			got = append(got, item.Name)
		}
		if !slices.Equal(got, want) || list.Total != int64(len(want)) {
			t.Errorf("%q: got %q (total %d), want %q", q, got, list.Total, want)
		}
	}

	page := decode[api.ProjectList](t, do(t, h, "GET", "/projects?q=website&limit=1&offset=1", ""), 200)
	if len(page.Items) != 1 || page.Items[0].Name != "Website relaunch" || page.Total != 2 {
		t.Errorf("second page = %+v", page)
	}
}

func TestTaskSearch(t *testing.T) {
	h := newAPI(t)
	p := createProject(t, h, "P")
	createTask(t, h, createProject(t, h, "Other"), `{"description":"Write copy"}`)
	copyDone := createTask(t, h, p, `{"description":"Write copy","status":"done"}`)
	late := createTask(t, h, p, fmt.Sprintf(`{"description":"Review COPY 100%%","dueDate":%q}`, day(-1)))
	domain := createTask(t, h, p, `{"description":"Buy domain"}`)

	for query, want := range map[string][]uuid.UUID{
		"?q=":                       {domain.Id, late.Id, copyDone.Id},
		"?q=copy":                   {late.Id, copyDone.Id},
		"?q=copy&status=done":       {copyDone.Id},
		"?q=copy&overdue=true":      {late.Id},
		"?q=domain&status=done":     {},
		"?q=%25":                    {late.Id},
		"?q=nothing+like+this+here": {},
	} {
		list := decode[api.TaskList](t, do(t, h, "GET", "/projects/"+p.Id.String()+"/tasks"+query, ""), 200)
		got := []uuid.UUID{}
		for _, item := range list.Items {
			got = append(got, item.Id)
		}
		if !slices.Equal(got, want) || list.Total != int64(len(want)) {
			t.Errorf("%q: got %v (total %d), want %v", query, got, list.Total, want)
		}
	}
}

func TestPagination(t *testing.T) {
	h := newAPI(t)
	var p api.Project
	for _, name := range []string{"a", "b", "c"} {
		p = createProject(t, h, name)
	}
	tasks := "/projects/" + p.Id.String() + "/tasks"
	for _, name := range []string{"a", "b", "c"} {
		createTask(t, h, p, fmt.Sprintf(`{"description":%q}`, name))
	}

	type list struct {
		Items                []struct{ Name, Description string }
		Total, Limit, Offset int
	}
	for _, path := range []string{"/projects", tasks} {
		for _, tt := range []struct {
			query         string
			want          []string
			limit, offset int
		}{
			{"", []string{"c", "b", "a"}, 20, 0},
			{"?limit=2", []string{"c", "b"}, 2, 0},
			{"?limit=2&offset=2", []string{"a"}, 2, 2},
			{"?limit=1&offset=1", []string{"b"}, 1, 1},
			{"?offset=10", []string{}, 20, 10},
		} {
			rec := do(t, h, "GET", path+tt.query, "")
			page := decode[list](t, rec, 200)
			got := []string{}
			for _, item := range page.Items {
				got = append(got, item.Name+item.Description) // each list has only one of them
			}
			if !slices.Equal(got, tt.want) || page.Total != 3 || page.Limit != tt.limit || page.Offset != tt.offset {
				t.Errorf("%s%s: got %s, want items %v", path, tt.query, rec.Body, tt.want)
			}
			if page.Items == nil {
				t.Errorf("%s%s: items must be an array: %s", path, tt.query, rec.Body)
			}
		}
	}
}

func TestPatchChangesOnlyWhatIsSent(t *testing.T) {
	h := newAPI(t)
	p := decode[api.Project](t, do(t, h, "POST", "/projects", `{"name":"P","description":"d"}`), 201)
	projectPath := "/projects/" + p.Id.String()
	for _, tt := range []struct{ body, name, description string }{
		{`{}`, "P", "d"},
		{`{"name":"Q"}`, "Q", "d"},
		{`{"description":"e"}`, "Q", "e"},
		{`{"description":""}`, "Q", ""},
	} {
		got := decode[api.Project](t, do(t, h, "PATCH", projectPath, tt.body), 200)
		if got.Name != tt.name || got.Description != tt.description {
			t.Errorf("%s: got %+v", tt.body, got)
		}
		if tt.body == "{}" && !got.UpdatedAt.Equal(p.UpdatedAt) {
			t.Error("an empty patch must not change updatedAt")
		}
	}

	task := createTask(t, h, p, `{"description":"t","dueDate":"2030-01-01","status":"in_progress"}`)
	path := taskPath(task)
	for _, tt := range []struct{ body, description, due, status string }{
		{`{}`, "t", "2030-01-01", "in_progress"},
		{`{"description":"u"}`, "u", "2030-01-01", "in_progress"},
		{`{"status":"done"}`, "u", "2030-01-01", "done"},
		{`{"dueDate":"2031-02-03"}`, "u", "2031-02-03", "done"},
		{`{"dueDate":null}`, "u", "", "done"},
	} {
		decode[api.Task](t, do(t, h, "PATCH", path, tt.body), 200)
		got := decode[api.Task](t, do(t, h, "GET", path, ""), 200)
		due := ""
		if got.DueDate != nil {
			due = got.DueDate.String()
		}
		if got.Description != tt.description || due != tt.due || string(got.Status) != tt.status {
			t.Errorf("%s: got %q, due %q, %s", tt.body, got.Description, due, got.Status)
		}
	}
}

func TestCreateTaskAcceptsNullDueDate(t *testing.T) {
	h := newAPI(t)
	if task := createTask(t, h, createProject(t, h, "P"), `{"description":"t","dueDate":null}`); task.DueDate != nil {
		t.Errorf("due date = %v, want none", task.DueDate)
	}
}

func TestTaskIsOnlyReachableThroughItsProject(t *testing.T) {
	h := newAPI(t)
	task := createTask(t, h, createProject(t, h, "Owner"), `{"description":"t"}`)
	wrong := task
	wrong.ProjectId = createProject(t, h, "Other").Id

	for _, r := range []struct{ method, body string }{
		{"GET", ""}, {"PATCH", `{}`}, {"PATCH", `{"description":"stolen"}`}, {"DELETE", ""},
	} {
		if e := decode[api.Error](t, do(t, h, r.method, taskPath(wrong), r.body), 404); e.Message != "task not found" {
			t.Errorf("%s %s: got %+v", r.method, r.body, e)
		}
	}
	if got := decode[api.Task](t, do(t, h, "GET", taskPath(task), ""), 200); got.Description != "t" {
		t.Errorf("task was changed through the wrong project: %+v", got)
	}
}

func TestProjectNamesAreUnique(t *testing.T) {
	h := newAPI(t)
	createProject(t, h, "Website")
	other := createProject(t, h, "Other")
	path := "/projects/" + other.Id.String()

	for _, r := range []struct{ method, path, body string }{
		{"POST", "/projects", `{"name":"Website"}`},
		{"POST", "/projects", `{"name":" wEBSITE "}`},
		{"PATCH", path, `{"name":"website"}`},
		{"POST", "/projects", `{"name":"Website\t"}`},
		{"POST", "/projects", `{"name":"\nWebsite"}`},
		{"PATCH", path, `{"name":"Website\u00a0"}`},
	} {
		e := decode[api.Error](t, do(t, h, r.method, r.path, r.body), 409)
		if e.Code != "project_name_taken" || e.Message != "a project with this name already exists" {
			t.Errorf("%s %s: got %+v", r.method, r.body, e)
		}
	}
	// A project does not conflict with itself, and a deleted name is free again.
	if p := decode[api.Project](t, do(t, h, "PATCH", path, `{"name":" OTHER\n"}`), 200); p.Name != "OTHER" {
		t.Errorf("name = %q, want it trimmed", p.Name)
	}
	if rec := do(t, h, "DELETE", path, ""); rec.Code != 204 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	createProject(t, h, "Other")
}
