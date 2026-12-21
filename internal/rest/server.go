// Package rest serves the HTTP API described in api/openapi.yaml. It only
// translates between HTTP and the service package, which holds the rules.
package rest

import (
	"bytes"
	"context"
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

	"projects-and-tasks-api/internal/rest/api"
	"projects-and-tasks-api/internal/service"
)

const maxBodyBytes = 1 << 20

type handler struct {
	svc  *service.Service
	ping func(context.Context) error
	log  *slog.Logger
}

var _ api.StrictServerInterface = (*handler)(nil)

// New returns the HTTP API. ping reports whether the database is reachable, and
// timeout limits how long each request may take.
func New(svc *service.Service, ping func(context.Context) error, timeout time.Duration, log *slog.Logger) *echo.Echo {
	e := echo.New()
	e.Logger = log
	e.Binder = jsonBinder{}
	e.HTTPErrorHandler = writeError(log)
	e.Use(logRequests(log), middleware.Recover(), middleware.BodyLimit(maxBodyBytes), limitTime(timeout))

	h := &handler{svc: svc, ping: ping, log: log}
	api.RegisterHandlers(e, api.NewStrictHandler(h, nil))
	return e
}

func limitTime(timeout time.Duration) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			ctx, cancel := context.WithTimeout(c.Request().Context(), timeout)
			defer cancel()
			c.SetRequest(c.Request().WithContext(ctx))
			return next(c)
		}
	}
}

// logRequests writes one line per request. Only server faults are errors; a
// client's bad request is routine.
func logRequests(log *slog.Logger) echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		HandleError: true, // render the error first, so the logged status is final
		LogMethod:   true,
		LogURI:      true,
		LogStatus:   true,
		LogLatency:  true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			level := slog.LevelInfo
			if v.Status >= http.StatusInternalServerError {
				level = slog.LevelError
			}
			log.Log(c.Request().Context(), level, "request",
				"method", v.Method, "uri", v.URI, "status", v.Status, "latency_ms", v.Latency.Milliseconds())
			return nil
		},
	})
}

func (h *handler) GetHealth(ctx context.Context, _ api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	if err := h.ping(ctx); err != nil {
		h.log.ErrorContext(ctx, "health check failed", "error", err)
		return nil, echo.ErrServiceUnavailable
	}
	return api.GetHealth200JSONResponse{Status: "ok"}, nil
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
