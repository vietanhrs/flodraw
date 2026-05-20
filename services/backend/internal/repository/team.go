package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Team mirrors the teams table.
type Team struct {
	ID          uuid.UUID
	Name        string
	OwnerUserID uuid.UUID
	CreatedBy   uuid.UUID
}

// UserTeam is a team plus the membership role for one user.
type UserTeam struct {
	Team
	Role string
}

// TeamRepo persists rows in teams and team_members.
type TeamRepo struct{}

// NewTeamRepo builds a stateless TeamRepo.
func NewTeamRepo() *TeamRepo { return &TeamRepo{} }

// CreateTeam inserts a team. Callers MUST also insert a matching
// team_members owner row in the same transaction; the deferred constraint
// trigger validates the pair at commit.
func (r *TeamRepo) CreateTeam(ctx context.Context, q Querier, name string, ownerUserID uuid.UUID, createdBy uuid.UUID) (Team, error) {
	const sql = `
INSERT INTO teams (name, created_by, owner_user_id)
VALUES ($1, $2, $3)
RETURNING id`
	var id uuid.UUID
	row := q.QueryRow(ctx, sql, name, createdBy, ownerUserID)
	if err := row.Scan(&id); err != nil {
		return Team{}, fmt.Errorf("insert team: %w", err)
	}
	return Team{ID: id, Name: name, OwnerUserID: ownerUserID, CreatedBy: createdBy}, nil
}

// AddMember inserts a team_members row. The team_id+user_id pair is the
// primary key; ErrUniqueViolation surfaces re-adds.
func (r *TeamRepo) AddMember(ctx context.Context, q Querier, teamID, userID uuid.UUID, role string) error {
	const sql = `INSERT INTO team_members (team_id, user_id, role) VALUES ($1, $2, $3)`
	if _, err := q.Exec(ctx, sql, teamID, userID, role); err != nil {
		if isUniqueViolation(err) {
			return ErrUniqueViolation
		}
		return fmt.Errorf("insert team_members: %w", err)
	}
	return nil
}

// ListTeamsForUser returns all teams the user belongs to with their role.
func (r *TeamRepo) ListTeamsForUser(ctx context.Context, q Querier, userID uuid.UUID) ([]UserTeam, error) {
	const sql = `
SELECT t.id, t.name, t.owner_user_id, t.created_by, tm.role
FROM team_members tm
JOIN teams t ON t.id = tm.team_id
WHERE tm.user_id = $1
ORDER BY t.created_at`
	rows, err := q.Query(ctx, sql, userID)
	if err != nil {
		return nil, fmt.Errorf("query teams for user: %w", err)
	}
	defer rows.Close()

	out := make([]UserTeam, 0)
	for rows.Next() {
		var ut UserTeam
		if err := rows.Scan(&ut.ID, &ut.Name, &ut.OwnerUserID, &ut.CreatedBy, &ut.Role); err != nil {
			return nil, fmt.Errorf("scan team row: %w", err)
		}
		out = append(out, ut)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate teams: %w", err)
	}
	return out, nil
}

// GetMembership returns the user's role in the team, or ErrNotFound if the
// user is not a member.
func (r *TeamRepo) GetMembership(ctx context.Context, q Querier, teamID, userID uuid.UUID) (string, error) {
	var role string
	row := q.QueryRow(ctx, `SELECT role FROM team_members WHERE team_id = $1 AND user_id = $2`, teamID, userID)
	if err := row.Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("query team membership: %w", err)
	}
	return role, nil
}

// IsAdmin reports whether the user has an admins row.
func (r *TeamRepo) IsAdmin(ctx context.Context, q Querier, userID uuid.UUID) (bool, error) {
	var exists bool
	row := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM admins WHERE user_id = $1)`, userID)
	if err := row.Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("query admin status: %w", err)
	}
	return exists, nil
}
