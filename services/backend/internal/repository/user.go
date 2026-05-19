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
