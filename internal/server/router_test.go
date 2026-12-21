package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"projects-and-tasks-api/internal/config"
	"projects-and-tasks-api/internal/service"
)

func TestRoutes(t *testing.T) {
	ping := func(context.Context) error { return nil }
	for _, debug := range []bool{true, false} {
		cfg := config.Config{RequestTimeout: time.Minute, Debug: debug}
		h := NewRouter(service.New(nil), ping, cfg, slog.New(slog.DiscardHandler))
		playground := 404
		if debug {
			playground = 200
		}
		for name, tt := range map[string]struct {
			method, path, body string
			status             int
			contains           string
		}{
			"playground":        {"GET", "/playground", "", playground, ""},
			"query":             {"POST", "/graphql", `{"query":"{ __typename }"}`, 200, `{"data":{"__typename":"Query"}}`},
			"query with GET":    {"GET", "/graphql?query={__typename}", "", 405, `{"message":"Method Not Allowed"}`},
			"oversized request": {"POST", "/graphql", `{"query":"` + strings.Repeat(" ", 1<<20) + `"}`, 413, `{"message":"Request Entity Too Large"}`},
			"REST":              {"GET", "/api/projects/nope", "", 400, "projectId"},
			"health":            {"GET", "/health", "", 200, `{"status":"ok"}`},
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
			if name == "playground" && debug {
				if page := rec.Body.String(); !strings.Contains(page, "graphql") || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
					t.Errorf("not a playground: %s %.200s", rec.Header(), page)
				}
			}
		}
	}
}

func TestHealthWithoutDatabase(t *testing.T) {
	ping := func(context.Context) error { return errors.New("dial tcp 10.0.0.5:5432") }
	h := NewRouter(service.New(nil), ping, config.Config{RequestTimeout: time.Minute}, slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/health", nil))
	want := `{"message":"Service Unavailable"}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 503 || got != want {
		t.Errorf("got %d %s, want 503 %s", rec.Code, got, want)
	}
}
