// Package rest serves the HTTP API described in api/openapi.yaml. It only
// translates between HTTP and the service package, which holds the rules.
package rest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/nickbg321/project-tracker-api/internal/rest/api"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

type handler struct {
	svc *service.Service
}

var _ api.StrictServerInterface = (*handler)(nil)

// BasePath comes before every path in api/openapi.yaml. Keep it in step with the
// server URL there.
const BasePath = "/api"

// Options configures the API.
type Options struct {
	MaxBodyBytes int64
	Log          *slog.Logger
}

// NewHandler returns the API, which answers requests under BasePath. It has its own
// Echo, because the binder and the error handler apply to a whole Echo. Recovery and the
// body limit are here so that their errors have the format of the API too.
func NewHandler(svc *service.Service, opts Options) http.Handler {
	e := echo.New()
	e.Logger = opts.Log
	e.Binder = jsonBinder{}
	e.HTTPErrorHandler = writeError(opts.Log)
	e.Use(middleware.Recover(), middleware.BodyLimit(opts.MaxBodyBytes))

	api.RegisterHandlersWithBaseURL(e, api.NewStrictHandler(&handler{svc: svc}, nil), BasePath)
	return e
}

var errTrailingData = errors.New("unexpected data after the JSON value")

// jsonBinder accepts exactly one JSON value. Echo's default binder also takes
// forms and XML, and treats an empty body as valid.
type jsonBinder struct{}

func (jsonBinder) Bind(c *echo.Context, target any) error {
	req := c.Request()
	if req.ContentLength == 0 {
		return badRequest("request body is empty")
	}
	if mediaType, _, _ := mime.ParseMediaType(req.Header.Get("Content-Type")); mediaType != "application/json" {
		return &apiError{status: http.StatusUnsupportedMediaType, message: "Content-Type must be application/json"}
	}
	var body json.RawMessage
	dec := json.NewDecoder(req.Body)
	err := dec.Decode(&body)
	if err == nil {
		if _, err = dec.Token(); errors.Is(err, io.EOF) {
			return decodeStrict(body, target)
		} else if err == nil {
			err = errTrailingData
		}
	}
	var sc echo.HTTPStatusCoder
	if errors.As(err, &sc) { // the body limit was hit
		return err
	}
	if errors.Is(err, os.ErrDeadlineExceeded) { // the server's ReadTimeout
		return &apiError{status: http.StatusRequestTimeout, message: "request body took too long to arrive"}
	}
	return badRequest(describeJSONError(err))
}

// decodeStrict decodes body, which must be valid JSON, into the struct that
// target points to. It rejects what encoding/json silently accepts, because the
// caller would believe it had taken effect: fields that are unknown, repeated or
// spelled in another case, and null for a field that cannot be null.
func decodeStrict(body json.RawMessage, target any) error {
	nullable := map[string]bool{} // every known field
	t := reflect.TypeOf(target).Elem()
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		nullable[name] = t.Field(i).Type.Kind() == reflect.Map // nullable.Nullable
	}

	dec := json.NewDecoder(bytes.NewReader(body))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return badRequest("request body must be a JSON object")
	}
	seen := map[string]bool{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return badRequest(describeJSONError(err))
		}
		name, _ := key.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return badRequest(describeJSONError(err))
		}
		canBeNull, known := nullable[name]
		switch {
		case !known:
			return badRequest(fmt.Sprintf("unknown field %q", name))
		case seen[name]:
			return badRequest(fmt.Sprintf("field %q is repeated", name))
		case string(value) == "null" && !canBeNull:
			return badRequest(fmt.Sprintf("field %q must not be null", name))
		}
		seen[name] = true
	}

	if err := json.Unmarshal(body, target); err != nil {
		return badRequest(describeJSONError(err))
	}
	return nil
}

// describeJSONError explains a decoding failure without quoting the decoder,
// whose messages contain Go type names.
func describeJSONError(err error) string {
	var wrongType *json.UnmarshalTypeError
	var badDate *time.ParseError
	switch {
	case errors.Is(err, io.EOF):
		return "request body is empty"
	case errors.As(err, &wrongType) && wrongType.Field != "":
		return fmt.Sprintf("field %q has the wrong type", wrongType.Field)
	case errors.As(err, &badDate), errors.As(err, &wrongType):
		// Dates decode themselves, so their errors do not name the field.
		return "dates must be real and written as YYYY-MM-DD"
	}
	return "request body is not valid JSON"
}

func mapSlice[T, U any](in []T, f func(T) U) []U {
	out := make([]U, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}
