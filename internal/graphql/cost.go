package graphql

import (
	"context"

	gqlgen "github.com/99designs/gqlgen/graphql"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"
)

const (
	maxCost      = 10_000 // for one request
	databaseCost = 10     // extra, for a field that queries the database
	maxPageSize  = 100    // the service refuses more
)

// databaseFields query the database, and so does every mutation.
var databaseFields = map[string]bool{
	"Query.projects":    true,
	"Query.project":     true,
	"Query.task":        true,
	"Project.tasks":     true,
	"Task.project":      true,
	"ProjectPage.total": true,
	"TaskPage.total":    true,
}

// costLimit refuses requests that ask for too much, before any of it is loaded.
//
// It replaces gqlgen's own limit, which calculates a fragment again each time it
// is used. Fragments that use each other twice then take twice as long per
// level, so that a tiny request can occupy the server for hours.
type costLimit struct{}

var _ interface {
	gqlgen.HandlerExtension
	gqlgen.OperationContextMutator
} = costLimit{}

func (costLimit) ExtensionName() string { return "CostLimit" }

func (costLimit) Validate(gqlgen.ExecutableSchema) error { return nil }

func (costLimit) MutateOperationContext(_ context.Context, op *gqlgen.OperationContext) *gqlerror.Error {
	c := costs{variables: op.Variables, fragments: map[string]cost{}}
	if c.of(op.Doc.Operations.ForName(op.OperationName).SelectionSet).flat <= maxCost {
		return nil
	}
	return &gqlerror.Error{
		Message:    "the request is too complex: ask for fewer items or fields",
		Extensions: map[string]any{"code": "query_too_complex"},
	}
}

// cost is what a set of fields costs. In a page, perItem is what each item
// costs; it counts once for every item the page can have.
type cost struct{ flat, perItem int }

type costs struct {
	variables map[string]any
	fragments map[string]cost // by name
}

func (c costs) of(fields ast.SelectionSet) cost {
	var sum cost
	for _, selection := range fields {
		var add cost
		switch s := selection.(type) {
		case *ast.Field:
			add = c.field(s)
		case *ast.InlineFragment:
			add = c.of(s.SelectionSet)
		case *ast.FragmentSpread:
			var known bool
			if add, known = c.fragments[s.Name]; !known {
				add = c.of(s.Definition.SelectionSet)
				c.fragments[s.Name] = add
			}
		}
		sum = cost{flat: capped(sum.flat + add.flat), perItem: capped(sum.perItem + add.perItem)}
	}
	return sum
}

func (c costs) field(f *ast.Field) cost {
	if f.Name == "__schema" || f.Name == "__type" {
		return cost{flat: 1} // reads no data
	}
	parent, children := f.ObjectDefinition.Name, c.of(f.SelectionSet)
	if f.Name == "items" {
		return cost{flat: 1, perItem: children.flat}
	}
	own := 1
	if parent == "Mutation" || databaseFields[parent+"."+f.Name] {
		own += databaseCost
	}
	return cost{flat: capped(own + children.flat + c.pageSize(f)*children.perItem)}
}

// pageSize returns the most items a page can have. Values that the service or
// gqlgen will refuse need no exact answer.
func (c costs) pageSize(f *ast.Field) int {
	if limit, ok := f.ArgumentMap(c.variables)["limit"]; ok {
		if n, err := gqlgen.UnmarshalInt(limit); err == nil {
			return min(max(n, 1), maxPageSize)
		}
	}
	return maxPageSize
}

// capped keeps sums and products small enough that they cannot overflow.
func capped(n int) int { return min(n, maxCost+1) }
