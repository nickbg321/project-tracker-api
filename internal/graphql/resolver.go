package graphql

import "github.com/nickbg321/project-tracker-api/internal/service"

// Resolver answers queries and mutations by calling the service.
type Resolver struct {
	svc *service.Service
}
