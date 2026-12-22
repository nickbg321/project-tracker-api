//go:build integration

package service_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nickbg321/project-tracker-api/internal/service"
	"github.com/nickbg321/project-tracker-api/test/dbtest"
)

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// batchData is a project with three tasks, a project with one, and one with none.
type batchData struct {
	svc     *service.Service
	a, b, c uuid.UUID
	aTasks  []service.Task // oldest first
	bTask   service.Task
}

func newBatchData(t *testing.T) batchData {
	t.Helper()
	ctx, svc := context.Background(), service.New(dbtest.NewStore(t, nil))
	project := func(name string) uuid.UUID {
		return must(svc.CreateProject(ctx, service.ProjectInput{Name: name}))(t).ID
	}
	task := func(project uuid.UUID, in service.TaskInput) service.Task {
		return must(svc.CreateTask(ctx, project, in))(t)
	}
	d := batchData{svc: svc, a: project("A"), b: project("B"), c: project("C")}
	yesterday := time.Now().UTC().AddDate(0, 0, -1)
	d.aTasks = []service.Task{
		task(d.a, service.TaskInput{Description: "write copy", DueDate: &yesterday}),
		task(d.a, service.TaskInput{Description: "write tests", Status: ptr(service.StatusDone)}),
		task(d.a, service.TaskInput{Description: "publish"}),
	}
	d.bTask = task(d.b, service.TaskInput{Description: "write to customers"})
	return d
}

func taskIDs(tasks map[uuid.UUID][]service.Task) map[uuid.UUID][]uuid.UUID {
	ids := map[uuid.UUID][]uuid.UUID{}
	for project, list := range tasks {
		for _, task := range list {
			ids[project] = append(ids[project], task.ID)
		}
	}
	return ids
}

func TestTasksByProject(t *testing.T) {
	d := newBatchData(t)
	oldest, middle, newest := d.aTasks[0].ID, d.aTasks[1].ID, d.aTasks[2].ID
	for name, tt := range map[string]struct {
		page service.PageRequest
		want map[uuid.UUID][]uuid.UUID
	}{
		"limit applies per project":  {service.PageRequest{Limit: ptr[int32](2)}, map[uuid.UUID][]uuid.UUID{d.a: {newest, middle}, d.b: {d.bTask.ID}}},
		"offset applies per project": {service.PageRequest{Offset: ptr[int32](2)}, map[uuid.UUID][]uuid.UUID{d.a: {oldest}}},
	} {
		got := must(d.svc.TasksByProject(context.Background(), []uuid.UUID{d.a, d.b, d.c, d.a}, service.TaskQuery{PageRequest: tt.page}))(t)
		if !reflect.DeepEqual(taskIDs(got), tt.want) {
			t.Errorf("%s: got %v, want %v", name, taskIDs(got), tt.want)
		}
	}
}

func TestTasksByProjectFilters(t *testing.T) {
	d := newBatchData(t)
	ctx := context.Background()
	for name, tt := range map[string]struct {
		query service.TaskQuery
		count int
	}{
		"all":         {service.TaskQuery{}, 3},
		"text":        {service.TaskQuery{Q: "WRITE"}, 2},
		"status":      {service.TaskQuery{Status: ptr(service.StatusDone)}, 1},
		"overdue":     {service.TaskQuery{Overdue: ptr(true)}, 1},
		"not overdue": {service.TaskQuery{Overdue: ptr(false)}, 2},
	} {
		want := must(d.svc.ListTasks(ctx, d.a, tt.query))(t)
		got := must(d.svc.TasksByProject(ctx, []uuid.UUID{d.a, d.b}, tt.query))(t)
		counts := must(d.svc.TaskCountsByProject(ctx, []uuid.UUID{d.a, d.b}, tt.query))(t)
		if len(want.Items) != tt.count || !reflect.DeepEqual(got[d.a], want.Items) {
			t.Errorf("%s: got %+v, want %d tasks: %+v", name, got[d.a], tt.count, want.Items)
		}
		if counts[d.a] != want.Total {
			t.Errorf("%s: counted %d, want %d", name, counts[d.a], want.Total)
		}
	}
}

func TestTaskCountsByProject(t *testing.T) {
	d := newBatchData(t)
	for name, tt := range map[string]struct {
		query service.TaskQuery
		want  map[uuid.UUID]int64
	}{
		"all":               {service.TaskQuery{}, map[uuid.UUID]int64{d.a: 3, d.b: 1}},
		"limit is no limit": {service.TaskQuery{PageRequest: service.PageRequest{Limit: ptr[int32](1)}}, map[uuid.UUID]int64{d.a: 3, d.b: 1}},
		"done":              {service.TaskQuery{Status: ptr(service.StatusDone)}, map[uuid.UUID]int64{d.a: 1}},
	} {
		got := must(d.svc.TaskCountsByProject(context.Background(), []uuid.UUID{d.a, d.b, d.c, d.a}, tt.query))(t)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
}

func TestProjectsByID(t *testing.T) {
	d := newBatchData(t)
	got := must(d.svc.ProjectsByID(context.Background(), []uuid.UUID{d.a, uuid.New(), d.c, d.a}))(t)
	if len(got) != 2 || got[d.a].Name != "A" || got[d.c].Name != "C" {
		t.Errorf("got %+v, want A and C", got)
	}
}

func TestBatchLimits(t *testing.T) {
	d := newBatchData(t)
	ctx, page := context.Background(), service.PageRequest{Limit: ptr[int32](101)}
	_, tasksErr := d.svc.TasksByProject(ctx, []uuid.UUID{d.a}, service.TaskQuery{PageRequest: page})
	_, projectsErr := d.svc.FindProjects(ctx, service.ProjectQuery{PageRequest: page})
	for name, err := range map[string]error{"tasks": tasksErr, "projects": projectsErr} {
		var invalid *service.ValidationError
		if !errors.As(err, &invalid) || len(invalid.Fields) != 1 || invalid.Fields[0].Field != "limit" {
			t.Errorf("%s: got %v, want a validation error for limit", name, err)
		}
	}
}
