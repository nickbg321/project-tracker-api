package graphql_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"projects-and-tasks-api/internal/db"
	"projects-and-tasks-api/internal/graphql"
	"projects-and-tasks-api/internal/service"
)

const (
	projectID = "0190a000-0000-7000-8000-000000000001"
	taskID    = "0190a000-0000-7000-8000-000000000002"
)

// fakeStore answers every lookup with err and counts the calls. Any other
// query panics on the nil embedded Querier.
type fakeStore struct {
	db.Querier
	err   error
	calls *atomic.Int64 // fields are resolved concurrently
}

func (f fakeStore) called() error {
	if f.calls != nil {
		f.calls.Add(1)
	}
	return f.err
}

func (f fakeStore) InTx(_ context.Context, fn func(db.Querier) error) error {
	if err := f.called(); err != nil {
		return err
	}
	return fn(f)
}

func (f fakeStore) GetProject(context.Context, uuid.UUID) (db.Project, error) {
	return db.Project{}, f.called()
}

func (f fakeStore) GetTask(context.Context, db.GetTaskParams) (db.GetTaskRow, error) {
	return db.GetTaskRow{}, f.called()
}

func (f fakeStore) ListProjects(context.Context, db.ListProjectsParams) ([]db.Project, error) {
	return nil, f.called()
}

func (f fakeStore) CountProjects(context.Context, db.CountProjectsParams) (int64, error) {
	return 0, f.called()
}

type gqlError struct {
	Message    string
	Path       []any
	Extensions struct {
		Code   string
		Fields []struct{ Field, Message string }
	}
}

type response struct {
	Data   json.RawMessage
	Errors []gqlError
}

func newHandler(store service.Store, log io.Writer) http.Handler {
	return graphql.NewHandler(service.New(store), graphql.Options{Log: slog.New(slog.NewTextHandler(log, nil))})
}

// run sends a query with its variables, which may be nil.
func run(t *testing.T, h http.Handler, query string, variables map[string]any) response {
	t.Helper()
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/graphql", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var r response
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body, err)
	}
	return r
}

func expectError(t *testing.T, r response, code string) gqlError {
	t.Helper()
	if len(r.Errors) != 1 || r.Errors[0].Extensions.Code != code {
		t.Fatalf("got errors %+v, want one with code %s", r.Errors, code)
	}
	return r.Errors[0]
}

// panicStore fails in a way no code expects.
type panicStore struct{ fakeStore }

func (panicStore) GetProject(context.Context, uuid.UUID) (db.Project, error) { panic("secret") }

func TestErrors(t *testing.T) {
	getProject := `{ project(id: "` + projectID + `") { id } }`
	unavailable := fakeStore{err: fmt.Errorf("secret: %w", context.DeadlineExceeded)}
	for name, tt := range map[string]struct {
		store               service.Store
		query               string
		code, message, path string
		logged              bool
	}{
		"malformed id":    {fakeStore{}, `{ project(id: "x") { id } }`, "bad_request", "ids must be UUIDs", "[project id]", false},
		"huge limit":      {fakeStore{}, `{ projects(limit: 99999999999) { limit } }`, "bad_request", "99999999999 overflows signed 32-bit integer", "[projects limit]", false},
		"limit too large": {fakeStore{}, `{ projects(limit: 101) { limit } }`, "validation_failed", "one or more values are not allowed", "[projects]", false},
		"schema":          {fakeStore{}, `{ __schema { queryType { name } } }`, "bad_request", "reading the schema is turned off", "[__schema]", false},
		"type":            {fakeStore{}, `{ __type(name: "Task") { name } }`, "bad_request", "reading the schema is turned off", "[__type]", false},
		"timeout":         {unavailable, getProject, "unavailable", "Service Unavailable", "[project]", true},
		"unexpected":      {fakeStore{err: errors.New("secret")}, getProject, "internal_error", "Internal Server Error", "[project]", true},
		"panic":           {panicStore{}, getProject, "internal_error", "Internal Server Error", "[project]", true},
	} {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			e := expectError(t, run(t, newHandler(tt.store, &logs), tt.query, nil), tt.code)
			if e.Message != tt.message || fmt.Sprint(e.Path) != tt.path {
				t.Errorf("got %+v, want message %q and path %s", e, tt.message, tt.path)
			}
			if got := strings.Contains(logs.String(), "secret"); got != tt.logged {
				t.Errorf("logged = %v, want %v; logs: %s", got, tt.logged, &logs)
			}
			if !tt.logged && logs.Len() > 0 {
				t.Errorf("a client mistake was logged: %s", &logs)
			}
		})
	}
}

func TestValidationErrorNamesTheField(t *testing.T) {
	calls := &atomic.Int64{}
	h := newHandler(fakeStore{calls: calls}, io.Discard)
	e := expectError(t, run(t, h, `{ projects(limit: 101) { limit } }`, nil), "validation_failed")
	if f := e.Extensions.Fields; len(f) != 1 || f[0].Field != "limit" || f[0].Message == "" {
		t.Errorf("fields = %+v, want limit", f)
	}
	if calls.Load() != 0 {
		t.Errorf("%d store calls", calls.Load())
	}
}

func TestMissingIsNull(t *testing.T) {
	h := newHandler(fakeStore{err: pgx.ErrNoRows}, io.Discard)
	r := run(t, h, `{ project(id: "`+projectID+`") { id } task(projectId: "`+projectID+`", id: "`+taskID+`") { id } }`, nil)
	if string(r.Data) != `{"project":null,"task":null}` || len(r.Errors) != 0 {
		t.Errorf("got %s, %+v", r.Data, r.Errors)
	}
}

func TestIntrospection(t *testing.T) {
	for _, debug := range []bool{true, false} {
		h := graphql.NewHandler(service.New(fakeStore{}), graphql.Options{Debug: debug, Log: slog.New(slog.DiscardHandler)})
		if r := run(t, h, `{ __schema { types { name } } }`, nil); (len(r.Errors) == 0) != debug {
			t.Errorf("debug %v: introspection gave %s, %+v", debug, r.Data, r.Errors)
		}
		for _, query := range []string{
			`{ projecx }`,
			`{ projects(statuss: PENDING) { total } }`,
			`{ projects(status: PENDIN) { total } }`,
			`{ projects { itemss { id } } }`,
			`mutation { createProject(input: {name: "x", descriptio: "y"}) { id } }`,
		} {
			r := run(t, h, query, nil)
			hinted := false
			for _, e := range r.Errors {
				hinted = hinted || strings.Contains(e.Message, "Did you mean")
			}
			if len(r.Errors) == 0 || hinted != debug {
				t.Errorf("debug %v: %s gave %+v", debug, query, r.Errors)
			}
		}
	}
}

func TestOnlyJSONPost(t *testing.T) {
	calls := &atomic.Int64{}
	h := newHandler(fakeStore{calls: calls}, io.Discard)
	query := `{projects{total}}`
	form := httptest.NewRequest("POST", "/graphql", strings.NewReader("query="+query))
	form.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, req := range []*http.Request{httptest.NewRequest("GET", "/graphql?query="+query, nil), form} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 400 || calls.Load() != 0 {
			t.Errorf("%s: status %d, %d store calls", req.Method, rec.Code, calls.Load())
		}
	}
}

func TestNullInputs(t *testing.T) {
	updateTask := `mutation($in: UpdateTaskInput!) { updateTask(projectId: "` + projectID + `", id: "` + taskID + `", input: $in) { id } }`
	for name, tt := range map[string]struct {
		query string
		input map[string]any
		field string
	}{
		"update name":             {`mutation($in: UpdateProjectInput!) { updateProject(id: "` + projectID + `", input: $in) { id } }`, map[string]any{"name": nil}, "name"},
		"update description":      {`mutation($in: UpdateProjectInput!) { updateProject(id: "` + projectID + `", input: $in) { id } }`, map[string]any{"description": nil}, "description"},
		"create description":      {`mutation($in: CreateProjectInput!) { createProject(input: $in) { id } }`, map[string]any{"name": "x", "description": nil}, "description"},
		"create task status":      {`mutation($in: CreateTaskInput!) { createTask(projectId: "` + projectID + `", input: $in) { id } }`, map[string]any{"description": "x", "status": nil}, "status"},
		"update task description": {updateTask, map[string]any{"description": nil}, "description"},
		"update task status":      {updateTask, map[string]any{"status": nil}, "status"},
		"literal":                 {`mutation { updateProject(id: "` + projectID + `", input: {name: null}) { id } }`, nil, "name"},
	} {
		t.Run(name, func(t *testing.T) {
			calls := &atomic.Int64{}
			e := expectError(t, run(t, newHandler(fakeStore{calls: calls}, io.Discard), tt.query, map[string]any{"in": tt.input}), "bad_request")
			if want := `field "` + tt.field + `" must not be null`; e.Message != want || calls.Load() != 0 {
				t.Errorf("got %q after %d store calls, want %q", e.Message, calls.Load(), want)
			}
		})
	}
}

func TestBadDates(t *testing.T) {
	for _, date := range []any{"", "2027-02-30", "2027-01-31T00:00:00Z", 5} {
		calls := &atomic.Int64{}
		h := newHandler(fakeStore{calls: calls}, io.Discard)
		for _, query := range []string{
			`mutation($date: Date) { createTask(projectId: "` + projectID + `", input: {description: "x", dueDate: $date}) { id } }`,
			`mutation($date: Date) { updateTask(projectId: "` + projectID + `", id: "` + taskID + `", input: {dueDate: $date}) { id } }`,
		} {
			e := expectError(t, run(t, h, query, map[string]any{"date": date}), "bad_request")
			if e.Message != "dates must be real and written as YYYY-MM-DD" || calls.Load() != 0 {
				t.Errorf("%v: got %q after %d store calls", date, e.Message, calls.Load())
			}
		}
	}
}
