package graphql

import "github.com/nickbg321/project-tracker-api/internal/graphql/model"

// maxComplexity allows, for example, 100 projects with 10 tasks each, with all
// their fields.
const maxComplexity = 10_000

// newComplexity says what lists cost: what is selected in them, once for every
// item they can have. gqlgen counts every other field as 1.
func newComplexity() ComplexityRoot {
	var c ComplexityRoot
	c.Query.Projects = func(child int, _ *string, _ *model.ProjectStatus, limit, _ int32) int {
		return listComplexity(child, limit)
	}
	c.Project.Tasks = func(child int, _ *string, _ *model.TaskStatus, _ *bool, limit, _ int32) int {
		return listComplexity(child, limit)
	}
	return c
}

// listComplexity caps both factors, so that nested lists cannot overflow. The
// service refuses limits outside 1 to 100 anyway.
func listComplexity(child int, limit int32) int {
	return 1 + min(child, maxComplexity+1)*int(min(max(limit, 1), 100))
}
