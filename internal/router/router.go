// Package router routes requests to the REST and GraphQL APIs, their docs and the health and readiness checks.
package router

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/nickbg321/project-tracker-api/internal/config"
	"github.com/nickbg321/project-tracker-api/internal/graphql"
	"github.com/nickbg321/project-tracker-api/internal/rest"
	"github.com/nickbg321/project-tracker-api/internal/service"
)

const (
	apiTitle     = "Projects and Tasks API"
	maxBodyBytes = 1 << 20
)

// New returns the REST and GraphQL APIs and the health and readiness checks. Request
// logging and the time limit apply to all of them. ping reports whether the database is reachable.
func New(svc *service.Service, ping func(context.Context) error, cfg config.Config, log *slog.Logger) http.Handler {
	e := echo.New()
	e.Logger = log
	e.Use(logRequests(log), middleware.Recover(), middleware.ContextTimeout(cfg.RequestTimeout))

	e.GET("/health", checkHealth)
	e.GET("/ready", checkReady(ping, log))

	restAPI := rest.NewHandler(svc, rest.Options{MaxBodyBytes: maxBodyBytes, Log: log})
	e.Any(rest.BasePath+"/*", echo.WrapHandler(restAPI))

	const graphqlPath = "/graphql"
	graphqlAPI := graphql.NewHandler(svc, graphql.Options{Debug: cfg.Debug, Log: log})
	e.POST(graphqlPath, echo.WrapHandler(graphqlAPI), middleware.BodyLimit(maxBodyBytes))
	if cfg.Debug {
		addRESTDocs(e)
		e.GET(graphqlPath, echo.WrapHandler(playground.Handler(apiTitle, graphqlPath)))
	}
	return e
}

// checkHealth answers 200 while the server is running. It leaves the database out,
// so that a database outage does not get healthy API instances restarted.
func checkHealth(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// checkReady answers 200 when the API can serve requests, or 503 when the database is unreachable.
func checkReady(ping func(context.Context) error, log *slog.Logger) echo.HandlerFunc {
	return func(c *echo.Context) error {
		ctx := c.Request().Context()
		if err := ping(ctx); err != nil {
			log.ErrorContext(ctx, "readiness check failed", "error", err)
			return echo.ErrServiceUnavailable
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	}
}
