// Package service holds the rules for projects and tasks. It knows nothing
// about HTTP, so every API (REST today) can share it.
package service

import (
	"strings"
)

const defaultLimit = 20

// Service manages projects and tasks.
type Service struct {
	store Store
}

// New returns a Service that keeps its data in store.
func New(store Store) *Service {
	return &Service{store: store}
}

// PageRequest selects part of a list. Nil values take the defaults.
type PageRequest struct {
	Limit  *int32 `validate:"omitempty,min=1,max=100"`
	Offset *int32 `validate:"omitempty,min=0"`
}

func (p PageRequest) values() (limit, offset int32) {
	return deref(p.Limit, defaultLimit), deref(p.Offset, 0)
}

// Page is part of a list, newest first. Total counts matches on all pages.
type Page[T any] struct {
	Items         []T
	Total         int64
	Limit, Offset int32
}

// likeEscaper makes the characters that are special in a LIKE pattern literal.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// searchPattern returns the ILIKE pattern for text that contains q. Nil, for a
// blank q, matches everything.
func searchPattern(q string) *string {
	if q = strings.TrimSpace(q); q == "" {
		return nil
	}
	// Postgres rejects invalid UTF-8, which a query string can contain.
	pattern := "%" + likeEscaper.Replace(strings.ToValidUTF8(q, "\uFFFD")) + "%"
	return &pattern
}

func deref[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}
