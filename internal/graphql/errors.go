package graphql

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"

	gqlgen "github.com/99designs/gqlgen/graphql"
	"github.com/vektah/gqlparser/v2/gqlerror"

	"github.com/nickbg321/project-tracker-api/internal/graphql/model"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

// presentError gives every error the code that REST uses for it. Only messages
// written for clients reach them; other errors are logged and hidden.
func presentError(log *slog.Logger) gqlgen.ErrorPresenterFunc {
	return func(ctx context.Context, err error) *gqlerror.Error {
		var gqlErr *gqlerror.Error
		if errors.As(err, &gqlErr) && gqlErr.Unwrap() == nil {
			return gqlErr // made by gqlgen, for example for a syntax error
		}

		var badInput *model.InputError
		var badInteger *gqlgen.IntegerError
		var badNumber *strconv.NumError
		var missing *service.NotFoundError
		var conflict *service.ConflictError
		var invalid *service.ValidationError
		code, message := "internal_error", http.StatusText(http.StatusInternalServerError)
		var fields []map[string]string
		switch {
		case refusedIntrospection(ctx):
			code, message = "bad_request", "reading the schema is turned off"
		case errors.As(err, &badInput):
			code, message = "bad_request", badInput.Message
		case errors.As(err, &badInteger):
			code, message = "bad_request", badInteger.Message
		case errors.As(err, &badNumber):
			code, message = "bad_request", "a number is not valid"
		case errors.As(err, &missing):
			code, message = "not_found", missing.Error()
		case errors.As(err, &conflict):
			code, message = conflict.Code, conflict.Message
		case errors.As(err, &invalid):
			code, message = "validation_failed", invalid.Error()
			for _, f := range invalid.Fields {
				fields = append(fields, map[string]string{"field": f.Field, "message": f.Message})
			}
		default:
			if service.IsUnavailable(err) {
				code, message = "unavailable", http.StatusText(http.StatusServiceUnavailable)
			}
			log.ErrorContext(ctx, "GraphQL field failed", "path", gqlgen.GetPath(ctx).String(), "error", err)
		}

		presented := &gqlerror.Error{Message: message, Path: gqlgen.GetPath(ctx), Extensions: map[string]any{"code": code}}
		if gqlErr != nil {
			presented.Path, presented.Locations = gqlErr.Path, gqlErr.Locations
		}
		if fields != nil {
			presented.Extensions["fields"] = fields
		}
		return presented
	}
}

// refusedIntrospection reports whether the current field reads the schema while
// that is off. gqlgen's error for it cannot be told apart from other errors.
func refusedIntrospection(ctx context.Context) bool {
	field := gqlgen.GetFieldContext(ctx)
	return field != nil && (field.Field.Name == "__schema" || field.Field.Name == "__type") &&
		gqlgen.GetOperationContext(ctx).DisableIntrospection
}

// recoverPanic turns a panic in a resolver into an error of that field.
func recoverPanic(log *slog.Logger) gqlgen.RecoverFunc {
	return func(ctx context.Context, panicked any) error {
		log.ErrorContext(ctx, "GraphQL resolver panicked", "panic", panicked, "stack", string(debug.Stack()))
		return fmt.Errorf("panic: %v", panicked)
	}
}
