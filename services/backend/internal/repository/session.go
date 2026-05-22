package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Session mirrors the sessions table. TokenHash is never reversible to the
// raw cookie value.
type Session struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
	CreatedAt time.Time
	RevokedAt *time.Time
}

// SessionRepo persists rows in the sessions table.
type SessionRepo struct{}

// NewSessionRepo builds a stateless SessionRepo.
func NewSessionRepo() *SessionRepo { return &SessionRepo{} }

// CreateSession inserts a new session row.
func (r *SessionRepo) CreateSession(ctx context.Context, q Querier, userID uuid.UUID, tokenHash string, expiresAt time.Time) (Session, error) {
	const sql = `INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, $2, $3) RETURNING id, created_at`
	s := Session{UserID: userID, TokenHash: tokenHash, ExpiresAt: expiresAt}
	row := q.QueryRow(ctx, sql, userID, tokenHash, expiresAt)
	if err := row.Scan(&s.ID, &s.CreatedAt); err != nil {
		return Session{}, fmt.Errorf("insert session: %w", err)
	}
	return s, nil
}

// GetSessionByTokenHash returns the session if it is still valid (not
// revoked and not expired). ErrNotFound otherwise.
func (r *SessionRepo) GetSessionByTokenHash(ctx context.Context, q Querier, tokenHash string) (Session, error) {
	const sql = `
SELECT id, user_id, token_hash, expires_at, created_at, revoked_at
FROM sessions
WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now()`
	var s Session
	row := q.QueryRow(ctx, sql, tokenHash)
	if err := row.Scan(&s.ID, &s.UserID, &s.TokenHash, &s.ExpiresAt, &s.CreatedAt, &s.RevokedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Session{}, ErrNotFound
		}
		return Session{}, fmt.Errorf("select session: %w", err)
	}
	return s, nil
}

// RevokeSession marks the session revoked. Returns (true, nil) when an
// active session was revoked, (false, nil) when the row was already
// revoked / missing — the operation is idempotent, but the caller may
// want to log the distinction (session-fixation attempts and ordinary
// repeat logouts both surface as no-ops, and the count is worth
// telemetering).
func (r *SessionRepo) RevokeSession(ctx context.Context, q Querier, id uuid.UUID, at time.Time) (bool, error) {
	const sql = `UPDATE sessions SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`
	tag, err := q.Exec(ctx, sql, id, at)
	if err != nil {
		return false, fmt.Errorf("revoke session: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}
