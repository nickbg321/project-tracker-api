package service

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nickbg321/project-tracker-api/internal/db"
)

// Store runs database queries, alone or together in a transaction.
type Store interface {
	db.Querier
	// InTx runs fn in a transaction, which is undone if fn returns an error.
	// Only queries made through the Querier that fn gets are part of it.
	InTx(ctx context.Context, fn func(db.Querier) error) error
}

type pgStore struct {
	*db.Queries
	pool *pgxpool.Pool
}

// NewStore returns a Store that uses the database behind pool.
func NewStore(pool *pgxpool.Pool) Store {
	return pgStore{Queries: db.New(pool), pool: pool}
}

func (s pgStore) InTx(ctx context.Context, fn func(db.Querier) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(s.WithTx(tx)) })
}
