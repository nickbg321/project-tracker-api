// Command api serves the projects and tasks API.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"

	"projects-and-tasks-api/internal/config"
	"projects-and-tasks-api/internal/graphql"
	"projects-and-tasks-api/internal/rest"
	"projects-and-tasks-api/internal/service"
)

const shutdownTimeout = 10 * time.Second

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop) // a second signal ends the process at once

	if err := run(ctx, log); err != nil {
		log.Error("exiting", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	return serve(ctx, cfg, shutdownTimeout, log)
}

// newServer returns the REST and GraphQL APIs and the health check. The settings and
// middleware of the REST server, such as its time and size limits, apply to all of
// them. ping reports whether the database is reachable.
func newServer(svc *service.Service, ping func(context.Context) error, cfg config.Config, log *slog.Logger) http.Handler {
	const path = "/graphql"
	e := rest.New(svc, cfg.RequestTimeout, log)
	e.GET("/health", checkHealth(ping, log))
	e.POST(path, echo.WrapHandler(graphql.NewHandler(svc, graphql.Options{Debug: cfg.Debug, Log: log})))
	if cfg.Debug {
		e.GET("/playground", echo.WrapHandler(playground.Handler("Projects and Tasks API", path)))
	}
	return e
}

// checkHealth answers 200, or 503 when the database is unreachable.
func checkHealth(ping func(context.Context) error, log *slog.Logger) echo.HandlerFunc {
	return func(c *echo.Context) error {
		ctx := c.Request().Context()
		if err := ping(ctx); err != nil {
			log.ErrorContext(ctx, "health check failed", "error", err)
			return echo.ErrServiceUnavailable
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	}
}

// serve runs the API until ctx ends. Requests then get the grace period to
// finish, and any that are still running after it are cancelled.
func serve(ctx context.Context, cfg config.Config, grace time.Duration, log *slog.Logger) error {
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

	handler := newServer(service.New(service.NewStore(pool)), ping, cfg, log)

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
