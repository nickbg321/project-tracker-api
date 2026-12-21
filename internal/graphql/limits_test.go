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

// Each fragment uses the next one twice. Whatever handles every use separately,
// such as gqlgen's complexity limit, would need hours for this.
func TestRepeatedFragmentsAreFast(t *testing.T) {
	const levels = 40
	var b strings.Builder
	b.WriteString("{ ...f0 }")
	for i := range levels {
		fmt.Fprintf(&b, " fragment f%d on Query { ...f%d ...f%d }", i, i+1, i+1)
	}
	fmt.Fprintf(&b, " fragment f%d on Query { __typename }", levels)

	start := time.Now()
	if r := run(t, newHandler(fakeStore{}, io.Discard), b.String(), nil); string(r.Data) != `{"__typename":"Query"}` {
		t.Errorf("got %s, %+v", r.Data, r.Errors)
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
