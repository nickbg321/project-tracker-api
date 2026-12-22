package graphql

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/vikstrous/dataloadgen"

	"github.com/nickbg321/project-tracker-api/internal/service"
)

type (
	projectLoader   = dataloadgen.Loader[uuid.UUID, service.Project]
	taskLoader      = dataloadgen.Loader[uuid.UUID, []service.Task]
	taskCountLoader = dataloadgen.Loader[uuid.UUID, int64]
)

// loaders collects the lookups that one request makes for many projects, and
// runs them together. It keeps no results, so a mutation is never followed by
// data from before it.
type loaders struct {
	svc      *service.Service
	options  []dataloadgen.Option
	projects *projectLoader

	mu     sync.Mutex // guards the maps
	tasks  map[taskKey]*taskLoader
	counts map[taskKey]*taskCountLoader
}

func newLoaders(svc *service.Service, wait time.Duration) *loaders {
	l := &loaders{
		svc:     svc,
		options: []dataloadgen.Option{dataloadgen.WithWait(wait), dataloadgen.WithoutCache()},
		tasks:   map[taskKey]*taskLoader{},
		counts:  map[taskKey]*taskCountLoader{},
	}
	l.projects = dataloadgen.NewLoader(l.fetchProjects, l.options...)
	return l
}

type loadersKey struct{}

func withLoaders(ctx context.Context, l *loaders) context.Context {
	return context.WithValue(ctx, loadersKey{}, l)
}

func loadersFrom(ctx context.Context) *loaders { return ctx.Value(loadersKey{}).(*loaders) }

// taskKey identifies a TaskQuery by its values, because equal queries can hold
// different pointers. Lookups with the same key can run together.
type taskKey struct {
	q, status                      string
	filterOverdue, overdue         bool
	limit, offset                  int32
	hasStatus, hasLimit, hasOffset bool
}

func keyOf(q service.TaskQuery) taskKey {
	key := taskKey{q: q.Q}
	if q.Status != nil {
		key.hasStatus, key.status = true, string(*q.Status)
	}
	if q.Overdue != nil {
		key.filterOverdue, key.overdue = true, *q.Overdue
	}
	if q.Limit != nil {
		key.hasLimit, key.limit = true, *q.Limit
	}
	if q.Offset != nil {
		key.hasOffset, key.offset = true, *q.Offset
	}
	return key
}

func (l *loaders) project(ctx context.Context, id uuid.UUID) (service.Project, error) {
	return l.projects.Load(ctx, id)
}

func (l *loaders) fetchProjects(ctx context.Context, ids []uuid.UUID) ([]service.Project, []error) {
	found, err := l.svc.ProjectsByID(ctx, ids)
	if err != nil {
		return nil, []error{err}
	}
	projects, errs := make([]service.Project, len(ids)), make([]error, len(ids))
	for i, id := range ids {
		if p, ok := found[id]; ok {
			projects[i] = p
		} else { // deleted since the task was read
			errs[i] = &service.NotFoundError{Resource: "project"}
		}
	}
	return projects, errs
}

func (l *loaders) tasksOf(ctx context.Context, projectID uuid.UUID, q service.TaskQuery) ([]service.Task, error) {
	return loaderFor(l, l.tasks, keyOf(q), func(ctx context.Context, ids []uuid.UUID) ([][]service.Task, []error) {
		tasks, err := l.svc.TasksByProject(ctx, ids, q)
		return inOrder(ids, tasks, err)
	}).Load(ctx, projectID)
}

func (l *loaders) taskCount(ctx context.Context, projectID uuid.UUID, q service.TaskQuery) (int64, error) {
	q.PageRequest = service.PageRequest{} // the total is the same for every page
	return loaderFor(l, l.counts, keyOf(q), func(ctx context.Context, ids []uuid.UUID) ([]int64, []error) {
		counts, err := l.svc.TaskCountsByProject(ctx, ids, q)
		return inOrder(ids, counts, err)
	}).Load(ctx, projectID)
}

// loaderFor returns the loader for key, and creates it on first use.
func loaderFor[T any](
	l *loaders, all map[taskKey]*dataloadgen.Loader[uuid.UUID, T], key taskKey,
	fetch func(context.Context, []uuid.UUID) ([]T, []error),
) *dataloadgen.Loader[uuid.UUID, T] {
	l.mu.Lock()
	defer l.mu.Unlock()
	if all[key] == nil {
		all[key] = dataloadgen.NewLoader(fetch, l.options...)
	}
	return all[key]
}

// inOrder lists the result for each id, which is the zero value if it has none.
func inOrder[T any](ids []uuid.UUID, results map[uuid.UUID]T, err error) ([]T, []error) {
	if err != nil {
		return nil, []error{err}
	}
	ordered := make([]T, len(ids))
	for i, id := range ids {
		ordered[i] = results[id]
	}
	return ordered, nil
}
