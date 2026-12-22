package router

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nickbg321/project-tracker-api/internal/config"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

func TestRoutes(t *testing.T) {
	ping := func(context.Context) error { return nil }
	for _, debug := range []bool{true, false} {
		cfg := config.Config{RequestTimeout: time.Minute, Debug: debug}
		h := New(service.New(nil), ping, cfg, slog.New(slog.DiscardHandler))
		// Without debug, /graphql exists but only takes POST.
		docs, playground := 404, 405
		if debug {
			docs, playground = 200, 200
		}
		for name, tt := range map[string]struct {
			method, path, body string
			status             int
			contains           string
		}{
			"REST docs":         {"GET", "/api", "", docs, ""},
			"REST docs script":  {"GET", "/api/docs/swagger-ui-bundle.js", "", docs, ""},
			"REST contract":     {"GET", "/api/openapi.yaml", "", docs, ""},
			"playground":        {"GET", "/graphql", "", playground, ""},
			"old playground":    {"GET", "/playground", "", 404, `{"message":"Not Found"}`},
			"query":             {"POST", "/graphql", `{"query":"{ __typename }"}`, 200, `{"data":{"__typename":"Query"}}`},
			"query with GET":    {"GET", "/graphql?query={__typename}", "", playground, ""},
			"query with PUT":    {"PUT", "/graphql", "", 405, `{"message":"Method Not Allowed"}`},
			"oversized request": {"POST", "/graphql", `{"query":"` + strings.Repeat(" ", 1<<20) + `"}`, 413, `{"message":"Request Entity Too Large"}`},
			"REST":              {"GET", "/api/projects/nope", "", 400, "projectId"},
			"health":            {"GET", "/health", "", 200, `{"status":"ok"}`},
			"ready":             {"GET", "/ready", "", 200, `{"status":"ok"}`},
			"health under /api": {"GET", "/api/health", "", 404, `"code":"not_found"`},
			"unknown path":      {"GET", "/projects", "", 404, `{"message":"Not Found"}`},
		} {
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.contains) {
				t.Errorf("debug %v, %s: got %d %.200s", debug, name, rec.Code, rec.Body)
			}
			if !debug {
				continue
			}
			want, ok := map[string]struct{ contentType, contains string }{
				"REST docs":        {"text/html", "/api/openapi.yaml"},
				"REST docs script": {"application/javascript", "SwaggerUIBundle"},
				"REST contract":    {"application/yaml", "- url: /api\n"},
				"playground":       {"text/html", "graphiql"},
				"query with GET":   {"text/html", "graphiql"},
			}[name]
			if ok && (!strings.HasPrefix(rec.Header().Get("Content-Type"), want.contentType) || !strings.Contains(rec.Body.String(), want.contains)) {
				t.Errorf("%s: want %s with %q, got %s %.200s", name, want.contentType, want.contains, rec.Header(), rec.Body)
			}
		}
	}
}

// An outage makes the API not ready, but the server itself is still healthy.
func TestChecksWithoutDatabase(t *testing.T) {
	ping := func(context.Context) error { return errors.New("dial tcp 10.0.0.5:5432") }
	h := New(service.New(nil), ping, config.Config{RequestTimeout: time.Minute}, slog.New(slog.DiscardHandler))
	for path, want := range map[string]struct {
		status int
		body   string
	}{
		"/health": {200, `{"status":"ok"}`},
		"/ready":  {503, `{"message":"Service Unavailable"}`},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != want.status || got != want.body {
			t.Errorf("%s: got %d %s, want %d %s", path, rec.Code, got, want.status, want.body)
		}
	}
}
