package rest

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/labstack/echo/v5"

	"github.com/nickbg321/project-tracker-api/internal/rest/api"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

// apiError is an error whose message is safe to show to clients.
type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string   { return e.message }
func (e *apiError) StatusCode() int { return e.status }

func badRequest(message string) error {
	return &apiError{status: http.StatusBadRequest, message: message}
}

var codes = map[int]string{
	http.StatusBadRequest:            "bad_request",
	http.StatusNotFound:              "not_found",
	http.StatusMethodNotAllowed:      "method_not_allowed",
	http.StatusRequestTimeout:        "request_timeout",
	http.StatusRequestEntityTooLarge: "payload_too_large",
	http.StatusUnsupportedMediaType:  "unsupported_media_type",
	http.StatusUnprocessableEntity:   "validation_failed",
	http.StatusInternalServerError:   "internal_error",
	http.StatusServiceUnavailable:    "unavailable",
}

// The generated code reports a bad path or query parameter as an HTTPError with
// this prefix, followed by the parser's own error.
var badParameter = regexp.MustCompile(`^Invalid format for parameter (\w+):`)

// writeError renders every error, including Echo's own, as an api.Error. Only
// messages from apiError and the service's own error types reach the client;
// anything else gets the standard text for its status.
func writeError(log *slog.Logger) echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		if r, _ := echo.UnwrapResponse(c.Response()); r != nil && r.Committed {
			return
		}

		var missing *service.NotFoundError
		var conflict *service.ConflictError
		var invalid *service.ValidationError
		status := http.StatusInternalServerError
		if s := echo.StatusCode(err); s != 0 {
			status = s
		} else if errors.As(err, &missing) {
			status = http.StatusNotFound
		} else if errors.As(err, &conflict) {
			status = http.StatusConflict
		} else if errors.As(err, &invalid) {
			status = http.StatusUnprocessableEntity
		} else if service.IsUnavailable(err) {
			status = http.StatusServiceUnavailable
		}
		body := api.Error{Code: codes[status], Message: http.StatusText(status)}
		if body.Code == "" {
			body.Code = "error"
		}

		var ae *apiError
		var he *echo.HTTPError
		switch {
		case errors.As(err, &ae):
			body.Message = ae.message
		case missing != nil:
			body.Message = missing.Error()
		case conflict != nil:
			body.Code, body.Message = conflict.Code, conflict.Message
		case invalid != nil:
			body.Message = invalid.Error()
			fields := mapSlice(invalid.Fields, func(f service.FieldError) api.FieldError { return api.FieldError(f) })
			body.Fields = &fields
		case status >= http.StatusInternalServerError:
			log.ErrorContext(c.Request().Context(), "request failed",
				"method", c.Request().Method, "path", c.Request().URL.Path, "error", err)
		case errors.As(err, &he):
			if m := badParameter.FindStringSubmatch(he.Message); m != nil {
				body.Message = fmt.Sprintf("parameter %q is not valid", m[1])
			}
		}

		if err := c.JSON(status, body); err != nil {
			log.WarnContext(c.Request().Context(), "writing error response", "error", err)
		}
	}
}
