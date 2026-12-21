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

	"projects-and-tasks-api/internal/graphql"
	"projects-and-tasks-api/internal/service"
)

const (
	projectFields = "id name description status createdAt updatedAt"
	taskFields    = "id description dueDate status overdue createdAt updatedAt"
)

func nested(projects, tasks string) string {
	return `projects(limit: ` + projects + `) { total items { ` + projectFields +
		` tasks(limit: ` + tasks + `) { total items { ` + taskFields + ` } } } }`
}

func manyDeletes(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "d%d: deleteProject(id: %q) ", i, projectID)
	}
	return "mutation { " + b.String() + "}"
}

func deepNesting(levels int) string {
	return "{ projects(limit: 100) { items { " +
		strings.Repeat("tasks(limit: 100) { items { project { ", levels) + "id" +
		strings.Repeat(" } } }", levels) + " } } }"
}

func repeatedFragments(levels int) string {
	var b strings.Builder
	b.WriteString("{ ...f0 }")
	for i := range levels {
		fmt.Fprintf(&b, " fragment f%d on Query { ...f%d ...f%d }", i, i+1, i+1)
	}
	fmt.Fprintf(&b, " fragment f%d on Query { __typename }", levels)
	return b.String()
}

func TestAcceptsReasonableRequests(t *testing.T) {
	calls := &atomic.Int64{}
	h := newHandler(fakeStore{calls: calls}, io.Discard)
	for name, query := range map[string]string{
		"100 projects with 10 tasks": "{ " + nested("100", "10") + " }",
		"in a fragment":              "{ ...p } fragment p on Query { " + nested("100", "10") + " }",
	} {
		calls.Store(0)
		if r := run(t, h, query, nil); len(r.Errors) > 0 || calls.Load() != 2 {
			t.Errorf("%s: %d store calls, %+v", name, calls.Load(), r.Errors)
		}
	}
}

func TestRefusesComplexRequests(t *testing.T) {
	calls := &atomic.Int64{}
	h := newHandler(fakeStore{calls: calls}, io.Discard)
	for name, tt := range map[string]struct {
		query     string
		variables map[string]any
	}{
		"100 projects with 100 tasks": {"{ " + nested("100", "100") + " }", nil},
		"limits in variables":         {"query($n: Int!) { " + nested("$n", "$n") + " }", map[string]any{"n": 100}},
		"limits in variable defaults": {"query($n: Int! = 100) { " + nested("$n", "$n") + " }", nil},
		"in a fragment":               {"{ ...p } fragment p on Query { " + nested("100", "100") + " }", nil},
		"items in a fragment":         {"{ projects(limit: 100) { ...i } } fragment i on ProjectPage { items { tasks(limit: 100) { ...t } } } fragment t on TaskPage { items { " + taskFields + " } }", nil},
		"in an inline fragment":       {"{ ... on Query { " + nested("100", "100") + " } }", nil},
		"deep nesting":                {deepNesting(30), nil},
	} {
		e := expectError(t, run(t, h, tt.query, tt.variables), "query_too_complex")
		if e.Message != "the request is too complex: ask for fewer items or fields" || calls.Load() != 0 {
			t.Errorf("%s: got %q after %d store calls", name, e.Message, calls.Load())
		}
	}
}

func TestRepeatedFragments(t *testing.T) {
	start := time.Now()
	expectError(t, run(t, newHandler(fakeStore{}, io.Discard), repeatedFragments(40), nil), "query_too_complex")
	if took := time.Since(start); took > time.Second {
		t.Errorf("took %s", took)
	}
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

func TestIntrospectionIsFree(t *testing.T) {
	h := graphql.NewHandler(service.New(fakeStore{}), graphql.Options{Debug: true, Log: slog.New(slog.DiscardHandler)})
	if r := run(t, h, introspection.Query, nil); len(r.Errors) > 0 {
		t.Errorf("got %+v", r.Errors)
	}
}
