package rest_test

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
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nickbg321/project-tracker-api/internal/config"
	"github.com/nickbg321/project-tracker-api/internal/db"
	"github.com/nickbg321/project-tracker-api/internal/rest/api"
	"github.com/nickbg321/project-tracker-api/internal/router"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

const (
	projectID = "0190a000-0000-7000-8000-000000000001"
	taskID    = "0190a000-0000-7000-8000-000000000002"
)

// fakeStore implements only what these tests reach. Any other call panics on
// the nil embedded Querier, which the server reports as a 500.
type fakeStore struct {
	db.Querier
	getProjectErr error
}

func (f fakeStore) InTx(_ context.Context, fn func(db.Querier) error) error { return fn(f) }

func (fakeStore) CreateProject(_ context.Context, p db.CreateProjectParams) (db.Project, error) {
	return db.Project{ID: uuid.New(), Name: p.Name, Description: p.Description}, nil
}

func (f fakeStore) GetProject(context.Context, uuid.UUID) (db.Project, error) {
	return db.Project{}, f.getProjectErr
}

func (fakeStore) GetTask(context.Context, uuid.UUID) (db.GetTaskRow, error) {
	return db.GetTaskRow{}, pgx.ErrNoRows
}

func newHandler(store service.Store) http.Handler {
	return newLoggingHandler(store, io.Discard)
}

// newLoggingHandler returns the API behind the real router, which logs to logs.
func newLoggingHandler(store service.Store, logs io.Writer) http.Handler {
	ping := func(context.Context) error { return nil }
	cfg := config.Config{RequestTimeout: time.Minute}
	return router.New(service.New(store), ping, cfg, slog.New(slog.NewTextHandler(logs, nil)))
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, wantStatus, rec.Body)
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body, err)
	}
	return v
}

func TestCreateProject(t *testing.T) {
	h := newHandler(fakeStore{})
	p := decode[api.Project](t, do(t, h, "POST", "/api/projects", `{"name":"Site","description":"New site"}`), 201)
	if p.Name != "Site" || p.Description != "New site" {
		t.Errorf("got %+v", p)
	}
}

func TestValidation(t *testing.T) {
	tasks := "/api/projects/" + projectID + "/tasks"
	tests := map[string]struct{ method, path, body, field string }{
		"missing name":        {"POST", "/api/projects", `{}`, "name"},
		"empty name":          {"POST", "/api/projects", `{"name":""}`, "name"},
		"blank name":          {"POST", "/api/projects", `{"name":"   "}`, "name"},
		"long name":           {"POST", "/api/projects", `{"name":"` + strings.Repeat("a", 201) + `"}`, "name"},
		"nul in name":         {"POST", "/api/projects", `{"name":"a\u0000b"}`, "name"},
		"nul in description":  {"POST", "/api/projects", `{"name":"a","description":"\u0000"}`, "description"},
		"long description":    {"POST", "/api/projects", `{"name":"a","description":"` + strings.Repeat("a", 5001) + `"}`, "description"},
		"patch empty name":    {"PATCH", "/api/projects/" + projectID, `{"name":""}`, "name"},
		"patch blank task":    {"PATCH", "/api/projects/" + projectID + "/tasks/" + taskID, `{"description":" "}`, "description"},
		"patch empty status":  {"PATCH", "/api/projects/" + projectID + "/tasks/" + taskID, `{"status":""}`, "status"},
		"empty task":          {"POST", tasks, `{"description":""}`, "description"},
		"blank task":          {"POST", tasks, `{"description":" \n"}`, "description"},
		"nul in task":         {"POST", tasks, `{"description":"a\u0000"}`, "description"},
		"unknown status":      {"POST", tasks, `{"description":"a","status":"overdue"}`, "status"},
		"empty status":        {"POST", tasks, `{"description":"a","status":""}`, "status"},
		"unknown status list": {"GET", tasks + "?status=late", "", "status"},
		"project status":      {"GET", "/api/projects?status=done", "", "status"},
		"limit too small":     {"GET", "/api/projects?limit=0", "", "limit"},
		"limit too large":     {"GET", "/api/projects?limit=101", "", "limit"},
		"negative offset":     {"GET", "/api/projects?offset=-1", "", "offset"},
		"long search":         {"GET", "/api/projects?q=" + strings.Repeat("a", 201), "", "q"},
		"nul in search":       {"GET", "/api/projects?q=a%00b", "", "q"},
		"long task search":    {"GET", tasks + "?q=" + strings.Repeat("a", 201), "", "q"},
	}
	h := newHandler(fakeStore{})
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			e := decode[api.Error](t, do(t, h, tt.method, tt.path, tt.body), 422)
			if e.Code != "validation_failed" || e.Fields == nil || len(*e.Fields) != 1 {
				t.Fatalf("got %+v", e)
			}
			if f := (*e.Fields)[0]; f.Field != tt.field || f.Message == "" {
				t.Errorf("field = %+v, want %q", f, tt.field)
			}
		})
	}
}

func TestNameLengthCountsCharacters(t *testing.T) {
	body := `{"name":"` + strings.Repeat("ж", 200) + `"}`
	decode[api.Project](t, do(t, newHandler(fakeStore{}), "POST", "/api/projects", body), 201)
}

func TestMalformed(t *testing.T) {
	tasks := "/api/projects/" + projectID + "/tasks"
	tests := map[string]struct{ method, path, body string }{
		"broken json":     {"POST", "/api/projects", `{"name":`},
		"empty body":      {"POST", "/api/projects", ""},
		"wrong type":      {"POST", "/api/projects", `{"name":5}`},
		"trailing data":   {"POST", "/api/projects", `{"name":"a"}{}`},
		"unknown field":   {"PATCH", "/api/projects/" + projectID + "/tasks/" + taskID, `{"due_date":"2027-02-15"}`},
		"impossible date": {"POST", tasks, `{"description":"a","dueDate":"2026-02-30"}`},
		"bad project id":  {"GET", "/api/projects/nope", ""},
		"bad limit":       {"GET", "/api/projects?limit=lots", ""},
		"huge offset":     {"GET", "/api/projects?offset=99999999999", ""},
	}
	h := newHandler(fakeStore{})
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			e := decode[api.Error](t, do(t, h, tt.method, tt.path, tt.body), 400)
			if e.Code != "bad_request" || e.Message == "" {
				t.Errorf("got %+v", e)
			}
		})
	}
}

func TestRejectsNonJSONAndOversizedBodies(t *testing.T) {
	h := newHandler(fakeStore{})

	req := httptest.NewRequest("POST", "/api/projects", strings.NewReader("name=a"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if e := decode[api.Error](t, rec, 415); e.Code != "unsupported_media_type" {
		t.Errorf("got %+v", e)
	}

	big := `{"name":"` + strings.Repeat("a", 2<<20) + `"}`
	if e := decode[api.Error](t, do(t, h, "POST", "/api/projects", big), 413); e.Code != "payload_too_large" {
		t.Errorf("got %+v", e)
	}
}

func TestNotFound(t *testing.T) {
	h := newHandler(fakeStore{getProjectErr: pgx.ErrNoRows})
	for _, r := range []struct{ method, path string }{
		{"GET", "/api/projects/" + projectID},
		{"GET", "/api/projects/" + projectID + "/tasks"},
		{"GET", "/api/projects/" + projectID + "/tasks/" + taskID},
		{"DELETE", "/api/projects/" + projectID + "/tasks/" + taskID},
		{"GET", "/api/tasks/" + taskID}, // tasks are only reachable through their project
		{"GET", "/api/nowhere"},
	} {
		if e := decode[api.Error](t, do(t, h, r.method, r.path, ""), 404); e.Code != "not_found" {
			t.Errorf("%s %s: got %+v", r.method, r.path, e)
		}
	}
}

func TestInternalErrorIsHidden(t *testing.T) {
	h := newHandler(fakeStore{getProjectErr: errors.New("secret")})
	rec := do(t, h, "GET", "/api/projects/"+projectID, "")
	if e := decode[api.Error](t, rec, 500); e.Code != "internal_error" {
		t.Errorf("got %+v", e)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("response leaks the cause: %s", rec.Body)
	}
}

func TestRequestLogLevels(t *testing.T) {
	for path, want := range map[string]string{
		"/api/projects/nope":         "level=INFO msg=request method=GET uri=/api/projects/nope status=400",
		"/api/projects/" + projectID: "level=ERROR msg=request method=GET uri=/api/projects/" + projectID + " status=500",
	} {
		var logs bytes.Buffer
		h := newLoggingHandler(fakeStore{getProjectErr: errors.New("boom")}, &logs)
		do(t, h, "GET", path, "")
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs = %s, want %s", &logs, want)
		}
	}
}

// stalledStore behaves like a database that never answers.
type stalledStore struct{ fakeStore }

func (stalledStore) GetProject(ctx context.Context, _ uuid.UUID) (db.Project, error) {
	if _, ok := ctx.Deadline(); !ok {
		return db.Project{}, errors.New("request has no deadline")
	}
	return db.Project{}, fmt.Errorf("query: %w", context.DeadlineExceeded)
}

func TestStalledDatabaseTimesOut(t *testing.T) {
	rec := do(t, newHandler(stalledStore{}), "GET", "/api/projects/"+projectID, "")
	if e := decode[api.Error](t, rec, 503); e.Code != "unavailable" {
		t.Errorf("got %+v", e)
	}
}

func TestUnreachableDatabaseIsUnavailable(t *testing.T) {
	_, refused := pgconn.Connect(context.Background(), "postgres://app@127.0.0.1:1/app?sslmode=disable")
	for name, err := range map[string]error{
		"refused":        refused,
		"shutting down":  &pgconn.PgError{Code: "57P01"},
		"connection cut": fmt.Errorf("query: %w", io.ErrUnexpectedEOF),
	} {
		rec := do(t, newHandler(fakeStore{getProjectErr: err}), "GET", "/api/projects/"+projectID, "")
		if e := decode[api.Error](t, rec, 503); e.Code != "unavailable" || e.Message != "Service Unavailable" {
			t.Errorf("%s: got %+v", name, e)
		}
	}
}

// slowBody behaves like a client that stops sending until the server gives up.
type slowBody struct{}

func (slowBody) Read([]byte) (int, error) { return 0, os.ErrDeadlineExceeded }

func TestSlowBodyTimesOut(t *testing.T) {
	req := httptest.NewRequest("POST", "/api/projects", io.MultiReader(strings.NewReader(`{"name":`), slowBody{}))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	newHandler(fakeStore{}).ServeHTTP(rec, req)
	if e := decode[api.Error](t, rec, 408); e.Code != "request_timeout" || e.Message != "request body took too long to arrive" {
		t.Errorf("got %+v", e)
	}
}

// Clients must only see messages written for them, never Go type names,
// library errors or details of the infrastructure.
func TestErrorMessagesHideInternals(t *testing.T) {
	const badJSON = "request body is not valid JSON"
	tasks := "/api/projects/" + projectID + "/tasks"
	tests := map[string]struct{ method, path, body, want string }{
		"wrong type":        {"POST", "/api/projects", `{"name":5}`, `field "name" has the wrong type`},
		"not an object":     {"POST", "/api/projects", `[]`, "request body must be a JSON object"},
		"null body":         {"POST", "/api/projects", `null`, "request body must be a JSON object"},
		"null patch":        {"PATCH", "/api/projects/" + projectID, `null`, "request body must be a JSON object"},
		"number":            {"POST", "/api/projects", `5`, "request body must be a JSON object"},
		"unknown field":     {"POST", "/api/projects", `{"nmae":"a"}`, `unknown field "nmae"`},
		"wrong case":        {"PATCH", "/api/projects/" + projectID, `{"NAME":"a"}`, `unknown field "NAME"`},
		"status on create":  {"POST", "/api/projects", `{"name":"a","status":"completed"}`, `unknown field "status"`},
		"status on change":  {"PATCH", "/api/projects/" + projectID, `{"status":"completed"}`, `unknown field "status"`},
		"wrong case null":   {"PATCH", "/api/projects/" + projectID + "/tasks/" + taskID, `{"DueDate":null}`, `unknown field "DueDate"`},
		"repeated field":    {"POST", "/api/projects", `{"name":"a","name":"b"}`, `field "name" is repeated`},
		"truncated":         {"POST", "/api/projects", `{"name":`, badJSON},
		"syntax":            {"POST", "/api/projects", `{name}`, badJSON},
		"trailing data":     {"POST", "/api/projects", `{"name":"a"}{}`, badJSON},
		"trailing garbage":  {"POST", "/api/projects", `{"name":"a"}x`, badJSON},
		"empty":             {"POST", "/api/projects", "", "request body is empty"},
		"only whitespace":   {"POST", "/api/projects", "  ", "request body is empty"},
		"impossible date":   {"POST", tasks, `{"description":"a","dueDate":"2026-02-30"}`, "dates must be real and written as YYYY-MM-DD"},
		"date not a string": {"POST", tasks, `{"description":"a","dueDate":5}`, "dates must be real and written as YYYY-MM-DD"},
		"null name":         {"PATCH", "/api/projects/" + projectID, `{"name":null}`, `field "name" must not be null`},
		"null description":  {"PATCH", "/api/projects/" + projectID, `{"description":null}`, `field "description" must not be null`},
		"null status":       {"PATCH", "/api/projects/" + projectID + "/tasks/" + taskID, `{"status":null}`, `field "status" must not be null`},
		"put is gone":       {"PUT", "/api/projects/" + projectID + "/tasks/" + taskID, `{"description":"a"}`, "Method Not Allowed"},
		"bad id":            {"GET", "/api/projects/nope", "", `parameter "projectId" is not valid`},
		"bad task id":       {"GET", tasks + "/nope", "", `parameter "taskId" is not valid`},
		"bad limit":         {"GET", "/api/projects?limit=lots", "", `parameter "limit" is not valid`},
		"bad overdue":       {"GET", tasks + "?overdue=maybe", "", `parameter "overdue" is not valid`},
		"unknown route":     {"GET", "/api/nowhere", "", "Not Found"},
		"wrong method":      {"PATCH", "/api/projects", "", "Method Not Allowed"},
	}
	h := newHandler(fakeStore{})
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var e api.Error
			rec := do(t, h, tt.method, tt.path, tt.body)
			if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
				t.Fatal(err)
			}
			if e.Message != tt.want {
				t.Errorf("%d message = %q, want %q", rec.Code, e.Message, tt.want)
			}
		})
	}
}
