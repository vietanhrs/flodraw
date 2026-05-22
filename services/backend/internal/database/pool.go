// Package database owns the PostgreSQL connection pool. Consumers depend on
// *pgxpool.Pool from the DI container; lifecycle (close on shutdown, ping on
// /readyz) lives here.
package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vietanhrs/flodraw/services/backend/internal/config"
)

// startupPingTimeout caps how long NewPool waits for the first
// connectivity check before giving up. Generous because pod startup
// can include cold DNS + TLS handshake on the first connection;
// readiness probes (/readyz) re-ping on a tighter budget.
const startupPingTimeout = 5 * time.Second

// NewPool builds a pgxpool from config and verifies connectivity with a
// bounded ping. Returns the pool on success; the caller owns Close().
func NewPool(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.Database.DSN)
	if err != nil {
		return nil, fmt.Errorf("parse database dsn: %w", err)
	}
	poolCfg.MaxConns = cfg.Database.MaxConns
	poolCfg.MinConns = cfg.Database.MinConns
	poolCfg.MaxConnLifetime = cfg.Database.MaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.Database.MaxConnIdleTime
	poolCfg.HealthCheckPeriod = cfg.Database.HealthCheckPing

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("open database pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, startupPingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}
