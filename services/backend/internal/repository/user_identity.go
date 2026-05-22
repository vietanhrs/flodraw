package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// UserIdentity mirrors the user_identities table.
type UserIdentity struct {
	ID              uuid.UUID
	UserID          uuid.UUID
	Provider        string
	ProviderSubject string
	Email           *string
	CreatedAt       time.Time
}

// UserIdentityRepo persists third-party identity links.
type UserIdentityRepo struct{}

// NewUserIdentityRepo builds a stateless UserIdentityRepo.
func NewUserIdentityRepo() *UserIdentityRepo { return &UserIdentityRepo{} }

const userIdentityColumns = `id, user_id, provider, provider_subject, email, created_at`

func scanUserIdentity(row pgx.Row) (UserIdentity, error) {
	var ident UserIdentity
	if err := row.Scan(&ident.ID, &ident.UserID, &ident.Provider, &ident.ProviderSubject, &ident.Email, &ident.CreatedAt); err != nil {
		return UserIdentity{}, err
	}
	return ident, nil
}

// GetByProviderSubject returns the linked identity, if any.
func (r *UserIdentityRepo) GetByProviderSubject(ctx context.Context, q Querier, provider, subject string) (UserIdentity, error) {
	row := q.QueryRow(ctx, `SELECT `+userIdentityColumns+` FROM user_identities WHERE provider = $1 AND provider_subject = $2`, provider, subject)
	ident, err := scanUserIdentity(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserIdentity{}, ErrNotFound
	}
	if err != nil {
		return UserIdentity{}, fmt.Errorf("select user identity: %w", err)
	}
	return ident, nil
}

// LinkIdentity links a provider subject to a user. If another callback wins
// the race first, the existing linked user id is returned.
func (r *UserIdentityRepo) LinkIdentity(ctx context.Context, q Querier, userID uuid.UUID, provider, subject, email string) (uuid.UUID, error) {
	const sql = `
INSERT INTO user_identities (user_id, provider, provider_subject, email)
VALUES ($1, $2, $3, $4)
ON CONFLICT (provider, provider_subject) DO UPDATE
SET email = EXCLUDED.email
RETURNING user_id`
	var linkedUserID uuid.UUID
	if err := q.QueryRow(ctx, sql, userID, provider, subject, email).Scan(&linkedUserID); err != nil {
		return uuid.Nil, fmt.Errorf("link user identity: %w", err)
	}
	return linkedUserID, nil
}
