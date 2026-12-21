// Package graphql serves the GraphQL API described in api/schema.graphql. It
// only translates between GraphQL and the service package, which holds the rules.
package graphql

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/transport"

	"projects-and-tasks-api/internal/service"
)

const defaultBatchWait = time.Millisecond

// Options configures the API.
type Options struct {
	// Debug lets clients read the schema, and suggests names for misspelt ones.
	Debug bool
	Log   *slog.Logger
	// BatchWait is how long a lookup waits for others to join it. Zero means 1ms.
	BatchWait time.Duration
}

// NewHandler returns the API. It accepts only POST requests with a JSON body.
func NewHandler(svc *service.Service, opts Options) http.Handler {
	if opts.BatchWait == 0 {
		opts.BatchWait = defaultBatchWait
	}

	// There is no cache for parsed queries: without authentication, anyone could
	// fill it with large ones.
	srv := handler.New(NewExecutableSchema(Config{Resolvers: &Resolver{svc: svc}}))
	srv.AddTransport(transport.POST{})
	srv.SetErrorPresenter(presentError(opts.Log))
	srv.SetRecoverFunc(recoverPanic(opts.Log))
	srv.Use(costLimit{})
	srv.SetDisableSuggestion(!opts.Debug)
	if opts.Debug {
		srv.Use(extension.Introspection{})
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv.ServeHTTP(w, r.WithContext(withLoaders(r.Context(), newLoaders(svc, opts.BatchWait))))
	})
}
