package main

import (
	"context"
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
		h := newServer(service.New(nil), ping, cfg, slog.New(slog.DiscardHandler))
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
			"query with GET":    {"GET", "/graphql?query={__typename}", "", 405, "method_not_allowed"},
			"oversized request": {"POST", "/graphql", `{"query":"` + strings.Repeat(" ", 1<<20) + `"}`, 413, "payload_too_large"},
			"REST":              {"GET", "/health", "", 200, "ok"},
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
