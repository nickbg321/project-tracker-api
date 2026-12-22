// Package server starts and stops the HTTP server.
package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"

	"github.com/nickbg321/project-tracker-api/internal/config"
	"github.com/nickbg321/project-tracker-api/internal/router"
	"github.com/nickbg321/project-tracker-api/internal/service"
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

	handler := router.New(service.New(service.NewStore(pool)), ping, cfg, log)

	// Closing the pool waits for the queries that are still running, so requests
	// must be cancelled first. Deferred calls run last to first.
	requests, cancelRequests := context.WithCancel(context.Background())
	defer cancelRequests()

	defer context.AfterFunc(ctx, func() { log.Info("shutting down") })()

	// Echo only logs a failed shutdown, so keep the error to return it.
	var shutdownErr error
	server := echo.StartConfig{
		Address:         fmt.Sprintf(":%d", cfg.Port),
		HideBanner:      true,
		GracefulTimeout: grace,
		OnShutdownError: func(err error) { shutdownErr = err },
		BeforeServeFunc: func(srv *http.Server) error {
			srv.BaseContext = func(net.Listener) context.Context { return requests }
			srv.ReadHeaderTimeout = 5 * time.Second
			// These cover the whole request, so they must outlast RequestTimeout.
			srv.ReadTimeout = cfg.RequestTimeout + 5*time.Second
			srv.WriteTimeout = cfg.RequestTimeout + 20*time.Second
			srv.IdleTimeout = 2 * time.Minute
			return nil
		},
	}
	if err := server.Start(ctx, handler); err != nil {
		return fmt.Errorf("serving: %w", err)
	}
	if shutdownErr != nil {
		return fmt.Errorf("shutting down: %w", shutdownErr)
	}
	return nil
}
