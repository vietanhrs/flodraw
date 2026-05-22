package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// OAuthState stores the server-side state for one OAuth login attempt.
type OAuthState struct {
	ID              uuid.UUID
	Provider        string
	StateHash       string
	ReturnURL       string
	InviteTokenHash *string
	ExpiresAt       time.Time
	ConsumedAt      *time.Time
	CreatedAt       time.Time
}

// OAuthStateRepo persists OAuth state rows.
type OAuthStateRepo struct{}

// NewOAuthStateRepo builds a stateless OAuthStateRepo.
func NewOAuthStateRepo() *OAuthStateRepo { return &OAuthStateRepo{} }

// CreateState inserts a pending OAuth state row.
func (r *OAuthStateRepo) CreateState(ctx context.Context, q Querier, s OAuthState) (OAuthState, error) {
	const sql = `
INSERT INTO oauth_states (provider, state_hash, return_url, invite_token_hash, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, created_at`
	row := q.QueryRow(ctx, sql, s.Provider, s.StateHash, s.ReturnURL, s.InviteTokenHash, s.ExpiresAt)
	if err := row.Scan(&s.ID, &s.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return OAuthState{}, ErrUniqueViolation
		}
		return OAuthState{}, fmt.Errorf("insert oauth state: %w", err)
	}
	return s, nil
}

// ConsumeState marks a state consumed and returns it. It only consumes unexpired
// pending rows so replayed or stale callbacks collapse to ErrNotFound.
func (r *OAuthStateRepo) ConsumeState(ctx context.Context, q Querier, provider, stateHash string, now time.Time) (OAuthState, error) {
	const sql = `
UPDATE oauth_states
SET consumed_at = $4
WHERE provider = $1
  AND state_hash = $2
  AND consumed_at IS NULL
  AND expires_at > $3
RETURNING id, provider, state_hash, return_url, invite_token_hash, expires_at, consumed_at, created_at`
	var s OAuthState
	row := q.QueryRow(ctx, sql, provider, stateHash, now, now)
	if err := row.Scan(&s.ID, &s.Provider, &s.StateHash, &s.ReturnURL, &s.InviteTokenHash, &s.ExpiresAt, &s.ConsumedAt, &s.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OAuthState{}, ErrNotFound
		}
		return OAuthState{}, fmt.Errorf("consume oauth state: %w", err)
	}
	return s, nil
}
