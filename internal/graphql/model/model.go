// Package model holds the GraphQL types that have no counterpart in the service
// package. The inputs are generated from api/schema.graphql.
package model

import (
	"io"
	"strconv"
	"time"

	"github.com/99designs/gqlgen/graphql"
	"github.com/google/uuid"

	"projects-and-tasks-api/internal/service"
)

// ProjectPage is part of a list of projects. Its items and total are loaded only
// when a request asks for them.
type ProjectPage struct {
	Query         service.ProjectQuery
	Limit, Offset int32
}

// TaskPage is part of a project's list of tasks. Its items and total are loaded
// only when a request asks for them.
type TaskPage struct {
	ProjectID     uuid.UUID
	Query         service.TaskQuery
	Limit, Offset int32
}

// InputError reports a value of the wrong form. Its message is safe to show to
// clients.
type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

func MarshalUUID(id uuid.UUID) graphql.Marshaler { return graphql.MarshalUUID(id) }

func UnmarshalUUID(v any) (uuid.UUID, error) {
	id, err := graphql.UnmarshalUUID(v)
	if err != nil {
		return uuid.Nil, &InputError{Message: "ids must be UUIDs"}
	}
	return id, nil
}

func MarshalDate(date time.Time) graphql.Marshaler {
	return graphql.WriterFunc(func(w io.Writer) {
		_, _ = io.WriteString(w, strconv.Quote(date.Format(time.DateOnly)))
	})
}

// UnmarshalDate is stricter than gqlgen's own, which takes "" for the year 1.
func UnmarshalDate(v any) (time.Time, error) {
	text, _ := v.(string)
	date, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return time.Time{}, &InputError{Message: "dates must be real and written as YYYY-MM-DD"}
	}
	return date, nil
}
