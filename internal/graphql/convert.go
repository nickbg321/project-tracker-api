package graphql

import (
	"errors"
	"fmt"

	gqlgen "github.com/99designs/gqlgen/graphql"

	"projects-and-tasks-api/internal/graphql/model"
	"projects-and-tasks-api/internal/service"
)

// text returns an optional string, or "" when it was left out.
func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// orNull returns nil for a project or task that does not exist.
func orNull[T any](v T, err error) (*T, error) {
	var missing *service.NotFoundError
	if errors.As(err, &missing) {
		return nil, nil
	}
	return orError(v, err)
}

// orError returns nil instead of a zero value when there is an error.
func orError[T any](v T, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	return &v, nil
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
	return service.TaskInput{Description: in.Description, DueDate: in.DueDate.Value(), Status: status}, err
}

func taskPatch(in model.UpdateTaskInput) (service.TaskPatch, error) {
	description, descriptionErr := notNull("description", in.Description)
	status, statusErr := notNull("status", in.Status)
	dueDate, setDueDate := in.DueDate.ValueOK()
	return service.TaskPatch{
		Description:  description,
		DueDate:      dueDate,
		ClearDueDate: setDueDate && dueDate == nil,
		Status:       status,
	}, errors.Join(descriptionErr, statusErr)
}
