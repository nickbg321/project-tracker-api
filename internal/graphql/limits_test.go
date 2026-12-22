package graphql_test

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/99designs/gqlgen/graphql/introspection"

	"github.com/nickbg321/project-tracker-api/internal/graphql"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

const (
	projectFields = "id name description status createdAt updatedAt"
	taskFields    = "id description dueDate status overdue createdAt updatedAt"
)

func nested(projects, tasks string) string {
	return `projects(limit: ` + projects + `) { total items { ` + projectFields +
		` tasks(limit: ` + tasks + `) { total items { ` + taskFields + ` } } } }`
}

func TestAcceptsReasonableRequests(t *testing.T) {
	calls := &atomic.Int64{}
	h := newHandler(fakeStore{calls: calls}, io.Discard)
	if r := run(t, h, "{ "+nested("100", "10")+" }", nil); len(r.Errors) > 0 || calls.Load() != 2 {
		t.Errorf("%d store calls, %+v", calls.Load(), r.Errors)
	}
}

func TestRefusesComplexRequests(t *testing.T) {
	const levels = 30 // deep enough that multiplying the limits would overflow
	deep := "{ projects(limit: 100) { items { " +
		strings.Repeat("tasks(limit: 100) { items { project { ", levels) + "id" + strings.Repeat(" } } }", levels) + " } } }"

	calls := &atomic.Int64{}
	h := newHandler(fakeStore{calls: calls}, io.Discard)
	for name, tt := range map[string]struct {
		query     string
		variables map[string]any
	}{
		"100 projects with 100 tasks": {"{ " + nested("100", "100") + " }", nil},
		"limits in variables":         {"query($n: Int!) { " + nested("$n", "$n") + " }", map[string]any{"n": 100}},
		"in a fragment":               {"{ ...p } fragment p on Query { " + nested("100", "100") + " }", nil},
		"through the tasks' project":  {"{ projects(limit: 100) { items { tasks(limit: 100) { items { project { tasks(limit: 100) { items { description } } } } } } } }", nil},
		"deep nesting":                {deep, nil},
	} {
		expectError(t, run(t, h, tt.query, tt.variables), "COMPLEXITY_LIMIT_EXCEEDED")
		if calls.Load() != 0 {
			t.Errorf("%s: %d store calls", name, calls.Load())
		}
	}
}

func manyDeletes(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "d%d: deleteProject(id: %q) ", i, projectID)
	}
	return "mutation { " + b.String() + "}"
}

// Checking a request takes time that grows with the square of its length, so
// long ones must be refused before that.
func TestRefusesLongRequests(t *testing.T) {
	calls := &atomic.Int64{}
	h := newHandler(fakeStore{calls: calls}, io.Discard)
	for name, query := range map[string]string{
		"many mutations":  manyDeletes(1000),
		"repeated fields": "{ " + strings.Repeat("projects { limit } ", 5000) + "}",
	} {
		start := time.Now()
		r := run(t, h, query, nil)
		if len(r.Errors) != 1 || calls.Load() != 0 {
			t.Errorf("%s: %d store calls, %+v", name, calls.Load(), r.Errors)
		}
		if took := time.Since(start); took > 500*time.Millisecond {
			t.Errorf("%s: took %s", name, took)
		}
	}
}

// Each fragment uses the next one twice. Whatever handles every use separately
// would need hours for this.
func TestRepeatedFragmentsAreFast(t *testing.T) {
	t.Skip("gqlgen v0.17.98 hangs here; remove this line when updating to a release with https://github.com/99designs/gqlgen/pull/4421")
	const levels = 40
	var b strings.Builder
	b.WriteString("{ ...f0 }")
	for i := range levels {
		fmt.Fprintf(&b, " fragment f%d on Query { ...f%d ...f%d }", i, i+1, i+1)
	}
	fmt.Fprintf(&b, " fragment f%d on Query { __typename }", levels)

	start := time.Now()
	if r := run(t, newHandler(fakeStore{}, io.Discard), b.String(), nil); len(r.Errors) != 1 {
		t.Errorf("got %s, %+v, want it refused as too complex", r.Data, r.Errors)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("took %s", took)
	}
}

// The playground sends this query to show the schema.
func TestIntrospectionQueryFitsTheLimit(t *testing.T) {
	h := graphql.NewHandler(service.New(fakeStore{}), graphql.Options{Debug: true, Log: slog.New(slog.DiscardHandler)})
	if r := run(t, h, introspection.Query, nil); len(r.Errors) > 0 {
		t.Errorf("got %+v", r.Errors)
	}
}
