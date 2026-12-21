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
	"github.com/vektah/gqlparser/v2/validator/rules"

	"projects-and-tasks-api/internal/service"
)

const (
	defaultBatchWait = time.Millisecond

	// maxTokens limits the length of a request, in names and symbols. Checking
	// a request takes time that grows with the square of its length, and does not
	// stop at the request timeout.
	maxTokens = 2000

	// maxComplexity is the number of fields a request may select. It does not take
	// into account how many items a list returns.
	maxComplexity = 100
)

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
	srv.SetParserTokenLimit(maxTokens)
	// Up to v0.17.98, a small request with nested fragments keeps this busy for
	// hours: https://github.com/99designs/gqlgen/issues/4420. The fix is merged, so
	// update gqlgen before opening the API to clients you do not trust.
	srv.Use(extension.FixedComplexityLimit(maxComplexity))
	srv.SetDisableSuggestion(!opts.Debug)
	if opts.Debug {
		srv.Use(extension.Introspection{})
	} else {
		srv.SetValidationRulesFn(rulesWithoutSuggestions)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv.ServeHTTP(w, r.WithContext(withLoaders(r.Context(), newLoaders(svc, opts.BatchWait))))
	})
}

// rulesWithoutSuggestions covers the hints that SetDisableSuggestion leaves in:
// those for arguments, types, enum values and input fields.
func rulesWithoutSuggestions() *rules.Rules {
	r := rules.NewDefaultRules()
	r.ReplaceRule(rules.KnownArgumentNamesRule.Name, rules.KnownArgumentNamesRuleWithoutSuggestions.RuleFunc)
	r.ReplaceRule(rules.KnownTypeNamesRule.Name, rules.KnownTypeNamesRuleWithoutSuggestions.RuleFunc)
	r.ReplaceRule(rules.ValuesOfCorrectTypeRule.Name, rules.ValuesOfCorrectTypeRuleWithoutSuggestions.RuleFunc)
	return r
}
