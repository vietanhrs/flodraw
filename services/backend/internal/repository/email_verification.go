package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EmailVerificationToken mirrors a row in email_verification_tokens.
// TokenHash is non-reversible.
type EmailVerificationToken struct {
	ID                     uuid.UUID
	UserID                 uuid.UUID
	Email                  string
	TokenHash              string
	PendingInviteTokenHash *string
	ExpiresAt              time.Time
	ConsumedAt             *time.Time
	CreatedAt              time.Time
}

// EmailVerificationRepo persists rows in email_verification_tokens.
type EmailVerificationRepo struct{}

// NewEmailVerificationRepo builds a stateless EmailVerificationRepo.
func NewEmailVerificationRepo() *EmailVerificationRepo { return &EmailVerificationRepo{} }

// CreateToken inserts a new verification token. The plaintext token is the
// caller's responsibility — only the hash is persisted.
func (r *EmailVerificationRepo) CreateToken(ctx context.Context, q Querier, t EmailVerificationToken) (EmailVerificationToken, error) {
	const sql = `
INSERT INTO email_verification_tokens (user_id, email, token_hash, pending_invite_token_hash, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, created_at`
	row := q.QueryRow(ctx, sql, t.UserID, t.Email, t.TokenHash, t.PendingInviteTokenHash, t.ExpiresAt)
	if err := row.Scan(&t.ID, &t.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return EmailVerificationToken{}, ErrUniqueViolation
		}
		return EmailVerificationToken{}, fmt.Errorf("insert verification token: %w", err)
	}
	return t, nil
}

// GetTokenByHash returns the verification token regardless of consumed_at
// or expires_at state. The service layer inspects those fields so it can
// surface distinct stable error codes (verification_token_consumed vs
// verification_token_expired vs verification_token_invalid) per OpenAPI.
func (r *EmailVerificationRepo) GetTokenByHash(ctx context.Context, q Querier, hash string) (EmailVerificationToken, error) {
	const sql = `
SELECT id, user_id, email, token_hash, pending_invite_token_hash, expires_at, consumed_at, created_at
FROM email_verification_tokens
WHERE token_hash = $1`
	var t EmailVerificationToken
	row := q.QueryRow(ctx, sql, hash)
	if err := row.Scan(&t.ID, &t.UserID, &t.Email, &t.TokenHash, &t.PendingInviteTokenHash, &t.ExpiresAt, &t.ConsumedAt, &t.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return EmailVerificationToken{}, ErrNotFound
		}
		return EmailVerificationToken{}, fmt.Errorf("select verification token: %w", err)
	}
	return t, nil
}

// MarkConsumed sets consumed_at on the token row. No-op if already consumed.
func (r *EmailVerificationRepo) MarkConsumed(ctx context.Context, q Querier, id uuid.UUID, at time.Time) error {
	tag, err := q.Exec(ctx, `UPDATE email_verification_tokens SET consumed_at = $2 WHERE id = $1 AND consumed_at IS NULL`, id, at)
	if err != nil {
		return fmt.Errorf("mark verification consumed: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
