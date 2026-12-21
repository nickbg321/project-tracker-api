package graphql

import (
	"errors"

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
	if err != nil {
		return nil, err
	}
	return &v, nil
}
