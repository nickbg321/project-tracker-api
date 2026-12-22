//go:build integration

// Package dbtest gives integration tests their own Postgres databases.
package dbtest

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nickbg321/project-tracker-api/db"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

// NewDatabase returns the URL of a new, empty database, so tests can run in
// parallel.
func NewDatabase(t *testing.T) string {
	t.Helper()
	t.Parallel()
	ctx := context.Background()

	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Fatal("TEST_DATABASE_URL is not set; use make test-integration")
	}
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

// NewStore returns a store on its own freshly migrated database. The tracer,
// which may be nil, sees every query the store runs.
func NewStore(t *testing.T, tracer pgx.QueryTracer) service.Store {
	t.Helper()
	ctx, databaseURL := context.Background(), NewDatabase(t)
	for range 2 { // the second run must be a harmless no-op
		if err := db.Migrate(ctx, databaseURL); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Tracer = tracer
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return service.NewStore(pool)
}
