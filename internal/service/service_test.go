package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nickbg321/project-tracker-api/internal/db"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

// fakeStore records what reaches the database. Calls it does not implement
// panic on the nil embedded Querier.
type fakeStore struct {
	db.Querier
	lockProjectErr error
	createdTask    db.CreateTaskParams
	listed         db.ListProjectsParams
}

func (f *fakeStore) InTx(_ context.Context, fn func(db.Querier) error) error { return fn(f) }

func (f *fakeStore) LockProject(context.Context, uuid.UUID) (string, error) {
	return "pending", f.lockProjectErr
}

func (f *fakeStore) LockProjectOfTask(context.Context, uuid.UUID) (db.LockProjectOfTaskRow, error) {
	return db.LockProjectOfTaskRow{Status: "pending"}, f.lockProjectErr
}

func (f *fakeStore) CountProjectTasks(context.Context, uuid.UUID) (db.CountProjectTasksRow, error) {
	return db.CountProjectTasksRow{Total: 1, Unfinished: 1}, nil
}

func (f *fakeStore) CreateTask(_ context.Context, p db.CreateTaskParams) (db.CreateTaskRow, error) {
	f.createdTask = p
	return db.CreateTaskRow{Status: p.Status}, nil
}

func (f *fakeStore) ListProjects(_ context.Context, p db.ListProjectsParams) ([]db.Project, error) {
	f.listed = p
	return nil, nil
}

func (f *fakeStore) CountProjects(context.Context, db.CountProjectsParams) (int64, error) {
	return 0, nil
}

func (f *fakeStore) GetTask(context.Context, uuid.UUID) (db.GetTaskRow, error) {
	return db.GetTaskRow{}, pgx.ErrNoRows
}

func (f *fakeStore) DeleteProject(context.Context, uuid.UUID) (int64, error) { return 0, nil }

func ptr[T any](v T) *T { return &v }

func TestDefaults(t *testing.T) {
	store := &fakeStore{}
	svc := service.New(store)

	task, err := svc.CreateTask(t.Context(), uuid.New(), service.TaskInput{Description: "a"})
	if err != nil || task.Status != service.StatusOpen || store.createdTask.Status != "open" {
		t.Errorf("task = %+v, stored = %+v, err = %v", task, store.createdTask, err)
	}
	page, err := svc.ListProjects(t.Context(), service.ProjectQuery{})
	if err != nil || page.Limit != 20 || page.Offset != 0 || store.listed.Limit != 20 {
		t.Errorf("page = %+v, stored = %+v, err = %v", page, store.listed, err)
	}
}

// Rejected input never reaches the store: the fake would panic.
func TestValidation(t *testing.T) {
	svc := service.New(&fakeStore{})
	ctx, id := t.Context(), uuid.New()
	second := func(_ any, err error) error { return err }

	for name, tt := range map[string]struct {
		err    error
		fields string
	}{
		"blank name":     {second(svc.CreateProject(ctx, service.ProjectInput{Name: " "})), "name"},
		"both fields":    {second(svc.UpdateProject(ctx, id, service.ProjectPatch{Name: ptr(""), Description: ptr(strings.Repeat("a", 5001))})), "name,description"},
		"blank task":     {second(svc.UpdateTask(ctx, id, service.TaskPatch{Description: ptr(" ")})), "description"},
		"unknown status": {second(svc.CreateTask(ctx, id, service.TaskInput{Description: "a", Status: ptr(service.Status("late"))})), "status"},
		"limit":          {second(svc.ListProjects(ctx, service.ProjectQuery{PageRequest: service.PageRequest{Limit: ptr(int32(101))}})), "limit"},
		"filter and paging": {second(svc.ListTasks(ctx, id, service.TaskQuery{
			Status: ptr(service.Status("late")), PageRequest: service.PageRequest{Offset: ptr(int32(-1))},
		})), "status,offset"},
	} {
		var invalid *service.ValidationError
		if !errors.As(tt.err, &invalid) {
			t.Errorf("%s: err = %v, want a ValidationError", name, tt.err)
			continue
		}
		var fields []string
		for _, f := range invalid.Fields {
			fields = append(fields, f.Field)
		}
		if got := strings.Join(fields, ","); got != tt.fields {
			t.Errorf("%s: fields = %q, want %q", name, got, tt.fields)
		}
	}
}

func TestNotFound(t *testing.T) {
	svc := service.New(&fakeStore{lockProjectErr: pgx.ErrNoRows})
	ctx, id := t.Context(), uuid.New()

	_, getErr := svc.GetTask(ctx, id)
	_, createErr := svc.CreateTask(ctx, id, service.TaskInput{Description: "a"})
	_, updateErr := svc.UpdateTask(ctx, id, service.TaskPatch{Status: ptr(service.StatusDone)})
	for _, tt := range []struct {
		err  error
		want string
	}{
		{getErr, "task"},
		{svc.DeleteProject(ctx, id), "project"},
		{createErr, "project"},
		{updateErr, "task"},
		{svc.DeleteTask(ctx, id), "task"},
	} {
		var missing *service.NotFoundError
		if !errors.As(tt.err, &missing) || missing.Resource != tt.want {
			t.Errorf("err = %v, want missing %s", tt.err, tt.want)
		}
	}
}
