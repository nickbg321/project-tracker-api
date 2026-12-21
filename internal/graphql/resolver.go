package graphql

import "projects-and-tasks-api/internal/service"

// Resolver answers queries and mutations by calling the service.
type Resolver struct {
	svc *service.Service
}
