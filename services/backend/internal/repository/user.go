package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// User mirrors the users table for callers in internal/service.
type User struct {
	ID              uuid.UUID
	Email           string
	DisplayName     string
	AvatarURL       *string
	PasswordHash    *string
	EmailVerifiedAt *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// UserRepo persists rows in the users table.
type UserRepo struct{}

// NewUserRepo builds a stateless UserRepo.
func NewUserRepo() *UserRepo { return &UserRepo{} }

// CreateUser inserts a new user. ErrUniqueViolation is returned when email
// already exists.
func (r *UserRepo) CreateUser(ctx context.Context, q Querier, u User) (User, error) {
	const sql = `
INSERT INTO users (email, display_name, avatar_url, password_hash, email_verified_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, created_at, updated_at`
	row := q.QueryRow(ctx, sql, u.Email, u.DisplayName, u.AvatarURL, u.PasswordHash, u.EmailVerifiedAt)
	if err := row.Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt); err != nil {
		if isUniqueViolation(err) {
			return User{}, ErrUniqueViolation
		}
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	return u, nil
}

// GetOrCreateOAuthUser inserts a verified OAuth user or returns the existing
// row when another signup/login path already owns the same email. The created
// flag is true only when this call inserted the row.
func (r *UserRepo) GetOrCreateOAuthUser(ctx context.Context, q Querier, u User) (User, bool, error) {
	const sql = `
WITH inserted AS (
  INSERT INTO users (email, display_name, avatar_url, password_hash, email_verified_at)
  VALUES ($1, $2, $3, NULL, $4)
  ON CONFLICT (email) DO NOTHING
  RETURNING ` + userColumns + `
)
SELECT ` + userColumns + `, true AS created
FROM inserted
UNION ALL
SELECT ` + userColumns + `, false AS created
FROM users
WHERE email = $1 AND NOT EXISTS (SELECT 1 FROM inserted)
LIMIT 1`
	var created bool
	row := q.QueryRow(ctx, sql, u.Email, u.DisplayName, u.AvatarURL, u.EmailVerifiedAt)
	if err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.AvatarURL, &u.PasswordHash, &u.EmailVerifiedAt, &u.CreatedAt, &u.UpdatedAt, &created); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, false, ErrNotFound
		}
		return User{}, false, fmt.Errorf("get or create oauth user: %w", err)
	}
	return u, created, nil
}

const userColumns = `id, email, display_name, avatar_url, password_hash, email_verified_at, created_at, updated_at`

func scanUser(row pgx.Row) (User, error) {
	var u User
	if err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.AvatarURL, &u.PasswordHash, &u.EmailVerifiedAt, &u.CreatedAt, &u.UpdatedAt); err != nil {
		return User{}, err
	}
	return u, nil
}

// GetUserByID returns a single user by primary key.
func (r *UserRepo) GetUserByID(ctx context.Context, q Querier, id uuid.UUID) (User, error) {
	row := q.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id)
	u, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("select user by id: %w", err)
	}
	return u, nil
}

// GetUsersByIDs returns users matching the given ids in a single round
// trip. Missing ids are silently skipped — callers that need an
// existence check should compare len(returned) against len(input).
//
// Pages list rendering in PageService.collectUsers used to call
// GetUserByID once per distinct created_by / updated_by, which is
// O(N) round-trips per /v1/pages response. Batching via `id = ANY($1)`
// collapses that to one query.
func (r *UserRepo) GetUsersByIDs(ctx context.Context, q Querier, ids []uuid.UUID) ([]User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `SELECT `+userColumns+` FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("select users by ids: %w", err)
	}
	defer rows.Close()
	out := make([]User, 0, len(ids))
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return out, nil
}

// GetUserByEmail returns a single user by case-insensitive email (CITEXT).
func (r *UserRepo) GetUserByEmail(ctx context.Context, q Querier, email string) (User, error) {
	row := q.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email)
	u, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("select user by email: %w", err)
	}
	return u, nil
}

// MarkEmailVerified sets email_verified_at to now() if currently NULL.
// Returns ErrNotFound if no row matched (already verified or user gone).
func (r *UserRepo) MarkEmailVerified(ctx context.Context, q Querier, userID uuid.UUID, at time.Time) error {
	tag, err := q.Exec(ctx, `UPDATE users SET email_verified_at = $2, updated_at = now() WHERE id = $1 AND email_verified_at IS NULL`, userID, at)
	if err != nil {
		return fmt.Errorf("mark email verified: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateOAuthProfile fills lightweight profile fields learned from an OAuth
// provider without overwriting an existing avatar with an empty value.
func (r *UserRepo) UpdateOAuthProfile(ctx context.Context, q Querier, userID uuid.UUID, displayName string, avatarURL *string) error {
	const sql = `
UPDATE users
SET display_name = CASE WHEN $2 <> '' THEN $2 ELSE display_name END,
    avatar_url = COALESCE($3, avatar_url),
    updated_at = now()
WHERE id = $1`
	tag, err := q.Exec(ctx, sql, userID, displayName, avatarURL)
	if err != nil {
		return fmt.Errorf("update oauth profile: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
