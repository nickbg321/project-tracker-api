// Package server runs the HTTP server, which serves the REST and GraphQL APIs and the
// health check.
package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"projects-and-tasks-api/internal/config"
	"projects-and-tasks-api/internal/service"
)

// Run runs the API until ctx ends. Requests then get the grace period to
// finish, and any that are still running after it are cancelled.
func Run(ctx context.Context, cfg config.Config, grace time.Duration, log *slog.Logger) error {
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("configuring database: %w", err)
	}
	defer pool.Close()

	ping := func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return pool.Ping(ctx)
	}

	handler := NewRouter(service.New(service.NewStore(pool)), ping, cfg, log)

	// Closing the pool waits for the queries that are still running, so requests
	// must be cancelled first. Deferred calls run last to first.
	requests, cancelRequests := context.WithCancel(context.Background())
	defer cancelRequests()

	srv := &http.Server{
		BaseContext:       func(net.Listener) context.Context { return requests },
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		// These cover the whole request, so they must outlast RequestTimeout.
		ReadTimeout:  cfg.RequestTimeout + 5*time.Second,
		WriteTimeout: cfg.RequestTimeout + 20*time.Second,
		IdleTimeout:  2 * time.Minute,
	}

	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Info("listening", "port", cfg.Port)

	select {
	case err := <-failed:
		return fmt.Errorf("serving: %w", err)
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutting down: %w", err)
	}
	return nil
}
