package graphql

import (
	"errors"
	"fmt"
	"strings"

	gqlgen "github.com/99designs/gqlgen/graphql"

	"github.com/nickbg321/project-tracker-api/internal/graphql/model"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

// text returns an optional string, or "" when it was left out.
func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func toProject(p service.Project) model.Project {
	return model.Project{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Status:      toStatus[model.ProjectStatus](p.Status),
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}

func toTask(t service.Task) model.Task {
	return model.Task{
		ID:          t.ID,
		ProjectID:   t.ProjectID,
		Description: t.Description,
		DueDate:     t.DueDate,
		Status:      toStatus[model.TaskStatus](t.Status),
		Overdue:     t.Overdue,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
}

// toStatus and fromStatus rely on both sides using the same words: the service
// writes them in lower case, and GraphQL in upper case.
func toStatus[M, S ~string](s S) M { return M(strings.ToUpper(string(s))) }

func fromStatus[S, M ~string](m *M) *S {
	if m == nil {
		return nil
	}
	s := S(strings.ToLower(string(*m)))
	return &s
}

// projectResult and taskResult convert what a service method returns.
func projectResult(p service.Project, err error) (*model.Project, error) {
	if err != nil {
		return nil, err
	}
	project := toProject(p)
	return &project, nil
}

func taskResult(t service.Task, err error) (*model.Task, error) {
	if err != nil {
		return nil, err
	}
	task := toTask(t)
	return &task, nil
}

func mapSlice[T, U any](in []T, f func(T) U) []U {
	out := make([]U, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}

// orNull returns nil for a project or task that does not exist.
func orNull[T any](v *T, err error) (*T, error) {
	var missing *service.NotFoundError
	if errors.As(err, &missing) {
		return nil, nil
	}
	return v, err
}

// notNull returns the value of an input field, or nil when it was left out. A
// null is an error, because the client would believe it had cleared the field.
func notNull[T any](field string, v gqlgen.Omittable[*T]) (*T, error) {
	value, set := v.ValueOK()
	if set && value == nil {
		return nil, &model.InputError{Message: fmt.Sprintf("field %q must not be null", field)}
	}
	return value, nil
}

func projectInput(in model.CreateProjectInput) (service.ProjectInput, error) {
	description, err := notNull("description", in.Description)
	return service.ProjectInput{Name: in.Name, Description: text(description)}, err
}

func projectPatch(in model.UpdateProjectInput) (service.ProjectPatch, error) {
	name, nameErr := notNull("name", in.Name)
	description, descriptionErr := notNull("description", in.Description)
	return service.ProjectPatch{Name: name, Description: description}, errors.Join(nameErr, descriptionErr)
}

func taskInput(in model.CreateTaskInput) (service.TaskInput, error) {
	status, err := notNull("status", in.Status)
	return service.TaskInput{Description: in.Description, DueDate: in.DueDate.Value(), Status: fromStatus[service.Status](status)}, err
}

func taskPatch(in model.UpdateTaskInput) (service.TaskPatch, error) {
	description, descriptionErr := notNull("description", in.Description)
	status, statusErr := notNull("status", in.Status)
	dueDate, setDueDate := in.DueDate.ValueOK()
	return service.TaskPatch{
		Description:  description,
		DueDate:      dueDate,
		ClearDueDate: setDueDate && dueDate == nil,
		Status:       fromStatus[service.Status](status),
	}, errors.Join(descriptionErr, statusErr)
}
