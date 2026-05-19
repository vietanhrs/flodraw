package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// MeResult is the shape returned by GET /v1/me.
type MeResult struct {
	User    repository.User
	Teams   []repository.UserTeam
	IsAdmin bool
}

// UserService loads the current user's profile, teams, and admin flag.
type UserService struct {
	pool  *pgxpool.Pool
	users *repository.UserRepo
	teams *repository.TeamRepo
}

// NewUserService wires the deps.
func NewUserService(pool *pgxpool.Pool, users *repository.UserRepo, teams *repository.TeamRepo) *UserService {
	return &UserService{pool: pool, users: users, teams: teams}
}

// IsAdmin reports whether the given user has an admins row.
func (s *UserService) IsAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	return s.teams.IsAdmin(ctx, s.pool, userID)
}

// GetMe returns the user, their teams, and whether they are an admin.
func (s *UserService) GetMe(ctx context.Context, userID uuid.UUID) (*MeResult, error) {
	user, err := s.users.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	teams, err := s.teams.ListTeamsForUser(ctx, s.pool, userID)
	if err != nil {
		return nil, fmt.Errorf("list teams: %w", err)
	}
	isAdmin, err := s.teams.IsAdmin(ctx, s.pool, userID)
	if err != nil {
		return nil, fmt.Errorf("check admin: %w", err)
	}
	return &MeResult{User: user, Teams: teams, IsAdmin: isAdmin}, nil
}
