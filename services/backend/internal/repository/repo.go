// Package repository owns PostgreSQL access. Repositories accept a Querier
// so they can run against either a pool or a transaction.
//
// All queries pass context to the driver and use parameterized placeholders.
// pgx error codes are translated to domain-level sentinels (ErrNotFound,
// ErrUniqueViolation) so callers in internal/service do not depend on pgx.
package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier is the subset of pgx the repositories use. Both *pgxpool.Pool and
// pgx.Tx implement it, so callers can pass either.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// DBExecutor is a Querier that can also start transactions. *pgxpool.Pool
// satisfies it; pgx.BeginFunc accepts anything with this Begin signature
// so the realtime hub can hold a DBExecutor instead of a concrete pool
// and tests can substitute a fake that wraps a Querier with a stub Begin.
type DBExecutor interface {
	Querier
	Begin(ctx context.Context) (pgx.Tx, error)
}

// ErrNotFound is returned when a SELECT finds no rows.
var ErrNotFound = errors.New("repository: not found")

// ErrUniqueViolation is returned when an INSERT/UPDATE collides with a
// UNIQUE constraint (Postgres SQLSTATE 23505).
var ErrUniqueViolation = errors.New("repository: unique violation")

// isUniqueViolation reports whether the error is a Postgres unique
// constraint failure.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
