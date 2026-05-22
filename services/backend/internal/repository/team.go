package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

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
	Role             string
	OwnerDisplayName string
}

// TeamMember is a team_members row joined with the users projection used by
// the wire schema (TeamMember in OpenAPI).
type TeamMember struct {
	User      User
	Role      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TeamInvite mirrors the team_invites table. Status is one of
// pending|accepted|declined|cancelled per the CHECK constraint.
type TeamInvite struct {
	ID          uuid.UUID
	TeamID      uuid.UUID
	Email       string
	Role        string
	Status      string
	TokenHash   string
	InvitedBy   uuid.UUID
	AcceptedBy  *uuid.UUID
	ExpiresAt   time.Time
	AcceptedAt  *time.Time
	DeclinedAt  *time.Time
	CancelledAt *time.Time
	LastSentAt  time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// IncomingTeamInvite is a pending invite addressed to the current user's
// email, joined with the target team so clients can render where the invite
// will take them without having the raw invite token.
type IncomingTeamInvite struct {
	Invite TeamInvite
	Team   Team
}

// TeamRepo persists rows in teams, team_members, and team_invites.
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

// GetTeamByID returns the team or ErrNotFound.
func (r *TeamRepo) GetTeamByID(ctx context.Context, q Querier, id uuid.UUID) (Team, error) {
	const sql = `SELECT id, name, owner_user_id, created_by FROM teams WHERE id = $1`
	var t Team
	row := q.QueryRow(ctx, sql, id)
	if err := row.Scan(&t.ID, &t.Name, &t.OwnerUserID, &t.CreatedBy); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Team{}, ErrNotFound
		}
		return Team{}, fmt.Errorf("select team: %w", err)
	}
	return t, nil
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
SELECT t.id, t.name, t.owner_user_id, t.created_by, tm.role, owner.display_name
FROM team_members tm
JOIN teams t ON t.id = tm.team_id
JOIN users owner ON owner.id = t.owner_user_id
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
		if err := rows.Scan(&ut.ID, &ut.Name, &ut.OwnerUserID, &ut.CreatedBy, &ut.Role, &ut.OwnerDisplayName); err != nil {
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

// ListMembers returns every team member joined with their user record,
// ordered owner-first then by created_at. Used by GET /v1/teams/{id}/members.
func (r *TeamRepo) ListMembers(ctx context.Context, q Querier, teamID uuid.UUID) ([]TeamMember, error) {
	const sql = `
SELECT u.id, u.email, u.display_name, u.avatar_url, u.password_hash, u.email_verified_at,
       u.created_at, u.updated_at,
       tm.role, tm.created_at, tm.updated_at
FROM team_members tm
JOIN users u ON u.id = tm.user_id
WHERE tm.team_id = $1
ORDER BY (tm.role = 'owner') DESC, tm.created_at`
	rows, err := q.Query(ctx, sql, teamID)
	if err != nil {
		return nil, fmt.Errorf("list team members: %w", err)
	}
	defer rows.Close()
	out := make([]TeamMember, 0)
	for rows.Next() {
		var m TeamMember
		if err := rows.Scan(
			&m.User.ID, &m.User.Email, &m.User.DisplayName, &m.User.AvatarURL, &m.User.PasswordHash, &m.User.EmailVerifiedAt, &m.User.CreatedAt, &m.User.UpdatedAt,
			&m.Role, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan team member: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetMember returns a single team member joined with their user record.
// ErrNotFound when the (team, user) pair has no row.
func (r *TeamRepo) GetMember(ctx context.Context, q Querier, teamID, userID uuid.UUID) (TeamMember, error) {
	const sql = `
SELECT u.id, u.email, u.display_name, u.avatar_url, u.password_hash, u.email_verified_at,
       u.created_at, u.updated_at,
       tm.role, tm.created_at, tm.updated_at
FROM team_members tm
JOIN users u ON u.id = tm.user_id
WHERE tm.team_id = $1 AND tm.user_id = $2`
	var m TeamMember
	row := q.QueryRow(ctx, sql, teamID, userID)
	if err := row.Scan(
		&m.User.ID, &m.User.Email, &m.User.DisplayName, &m.User.AvatarURL, &m.User.PasswordHash, &m.User.EmailVerifiedAt, &m.User.CreatedAt, &m.User.UpdatedAt,
		&m.Role, &m.CreatedAt, &m.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TeamMember{}, ErrNotFound
		}
		return TeamMember{}, fmt.Errorf("select team member: %w", err)
	}
	return m, nil
}

// UpdateMemberRole sets the member's role. The owner-protection trigger
// rejects demoting an owner; callers should pre-check and reject with a
// clean error before calling this. ErrNotFound when the pair has no row.
func (r *TeamRepo) UpdateMemberRole(ctx context.Context, q Querier, teamID, userID uuid.UUID, role string) error {
	const sql = `
UPDATE team_members SET role = $3, updated_at = now()
WHERE team_id = $1 AND user_id = $2`
	tag, err := q.Exec(ctx, sql, teamID, userID, role)
	if err != nil {
		return fmt.Errorf("update team member role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RemoveMember deletes the team_members row. The owner-protection trigger
// rejects removing an owner; callers should pre-check. ErrNotFound when the
// pair has no row.
func (r *TeamRepo) RemoveMember(ctx context.Context, q Querier, teamID, userID uuid.UUID) error {
	tag, err := q.Exec(ctx, `DELETE FROM team_members WHERE team_id = $1 AND user_id = $2`, teamID, userID)
	if err != nil {
		return fmt.Errorf("delete team member: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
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

// ----- team_invites -----

const inviteColumns = `
id, team_id, email, role, status, token_hash, invited_by, accepted_by,
expires_at, accepted_at, declined_at, cancelled_at, last_sent_at, created_at, updated_at`

func scanInvite(row pgx.Row) (TeamInvite, error) {
	var t TeamInvite
	if err := row.Scan(
		&t.ID, &t.TeamID, &t.Email, &t.Role, &t.Status, &t.TokenHash, &t.InvitedBy, &t.AcceptedBy,
		&t.ExpiresAt, &t.AcceptedAt, &t.DeclinedAt, &t.CancelledAt, &t.LastSentAt, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return TeamInvite{}, err
	}
	return t, nil
}

// CreateInviteInput captures the fields callers set when issuing an invite.
type CreateInviteInput struct {
	TeamID    uuid.UUID
	Email     string
	Role      string
	TokenHash string
	InvitedBy uuid.UUID
	ExpiresAt time.Time
}

// CreateInvite inserts a new team_invites row with status='pending'. Returns
// ErrUniqueViolation when a pending invite for (team_id, email) already
// exists (partial unique index idx_team_invites_open_email).
func (r *TeamRepo) CreateInvite(ctx context.Context, q Querier, in CreateInviteInput) (TeamInvite, error) {
	const sql = `
INSERT INTO team_invites (team_id, email, role, token_hash, invited_by, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING ` + inviteColumns
	row := q.QueryRow(ctx, sql, in.TeamID, in.Email, in.Role, in.TokenHash, in.InvitedBy, in.ExpiresAt)
	t, err := scanInvite(row)
	if err != nil {
		if isUniqueViolation(err) {
			return TeamInvite{}, ErrUniqueViolation
		}
		return TeamInvite{}, fmt.Errorf("insert team invite: %w", err)
	}
	return t, nil
}

// RefreshInviteInput captures the fields a resend updates: a fresh token,
// fresh expiry, and last_sent_at bumped to now(). Role is optional — when
// non-empty (POST /v1/teams/{id}/members re-invites with an updated role)
// the role is replaced; when empty the existing role is preserved.
type RefreshInviteInput struct {
	ID        uuid.UUID
	TokenHash string
	Role      string
	ExpiresAt time.Time
}

// RefreshPendingInvite bumps last_sent_at, regenerates the token, extends
// expires_at, and optionally rewrites role on an existing pending invite.
// ErrNotFound when the invite does not exist or is no longer pending.
func (r *TeamRepo) RefreshPendingInvite(ctx context.Context, q Querier, in RefreshInviteInput) (TeamInvite, error) {
	const sql = `
UPDATE team_invites
SET token_hash = $2,
    expires_at = $3,
    role = CASE WHEN $4::text = '' THEN role ELSE $4 END,
    last_sent_at = now(),
    updated_at = now()
WHERE id = $1 AND status = 'pending'
RETURNING ` + inviteColumns
	row := q.QueryRow(ctx, sql, in.ID, in.TokenHash, in.ExpiresAt, in.Role)
	t, err := scanInvite(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return TeamInvite{}, ErrNotFound
	}
	if err != nil {
		return TeamInvite{}, fmt.Errorf("refresh team invite: %w", err)
	}
	return t, nil
}

// GetInviteByID returns the invite (any status) or ErrNotFound.
func (r *TeamRepo) GetInviteByID(ctx context.Context, q Querier, id uuid.UUID) (TeamInvite, error) {
	row := q.QueryRow(ctx, `SELECT `+inviteColumns+` FROM team_invites WHERE id = $1`, id)
	t, err := scanInvite(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return TeamInvite{}, ErrNotFound
	}
	if err != nil {
		return TeamInvite{}, fmt.Errorf("select team invite: %w", err)
	}
	return t, nil
}

// GetInviteByTokenHash returns the invite (any status) or ErrNotFound.
func (r *TeamRepo) GetInviteByTokenHash(ctx context.Context, q Querier, hash string) (TeamInvite, error) {
	row := q.QueryRow(ctx, `SELECT `+inviteColumns+` FROM team_invites WHERE token_hash = $1`, hash)
	t, err := scanInvite(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return TeamInvite{}, ErrNotFound
	}
	if err != nil {
		return TeamInvite{}, fmt.Errorf("select team invite by token: %w", err)
	}
	return t, nil
}

// GetPendingInviteForEmail returns the pending invite for (team, email) or
// ErrNotFound. Used by POST /v1/teams/{id}/members to decide whether to
// create a new invite or refresh the existing one.
func (r *TeamRepo) GetPendingInviteForEmail(ctx context.Context, q Querier, teamID uuid.UUID, email string) (TeamInvite, error) {
	const sql = `
SELECT ` + inviteColumns + `
FROM team_invites
WHERE team_id = $1 AND email = $2 AND status = 'pending'`
	row := q.QueryRow(ctx, sql, teamID, email)
	t, err := scanInvite(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return TeamInvite{}, ErrNotFound
	}
	if err != nil {
		return TeamInvite{}, fmt.Errorf("select pending invite: %w", err)
	}
	return t, nil
}

// ListPendingInvitesByTeam returns invites with status='pending' for the
// team, newest first.
func (r *TeamRepo) ListPendingInvitesByTeam(ctx context.Context, q Querier, teamID uuid.UUID) ([]TeamInvite, error) {
	const sql = `
SELECT ` + inviteColumns + `
FROM team_invites WHERE team_id = $1 AND status = 'pending'
ORDER BY created_at DESC`
	rows, err := q.Query(ctx, sql, teamID)
	if err != nil {
		return nil, fmt.Errorf("list team invites: %w", err)
	}
	defer rows.Close()
	out := make([]TeamInvite, 0)
	for rows.Next() {
		t, err := scanInvite(rows)
		if err != nil {
			return nil, fmt.Errorf("scan team invite: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListPendingIncomingInvites returns non-expired pending invites addressed
// to the given email. Raw invite tokens are intentionally not stored, so
// authenticated clients accept these by invite id instead.
func (r *TeamRepo) ListPendingIncomingInvites(ctx context.Context, q Querier, email string) ([]IncomingTeamInvite, error) {
	const sql = `
SELECT
  ti.id, ti.team_id, ti.email, ti.role, ti.status, ti.token_hash, ti.invited_by, ti.accepted_by,
  ti.expires_at, ti.accepted_at, ti.declined_at, ti.cancelled_at, ti.last_sent_at, ti.created_at, ti.updated_at,
  t.id, t.name, t.owner_user_id, t.created_by
FROM team_invites ti
JOIN teams t ON t.id = ti.team_id
WHERE ti.email = $1 AND ti.status = 'pending' AND ti.expires_at > now()
ORDER BY ti.created_at DESC`
	rows, err := q.Query(ctx, sql, email)
	if err != nil {
		return nil, fmt.Errorf("list incoming invites: %w", err)
	}
	defer rows.Close()
	out := make([]IncomingTeamInvite, 0)
	for rows.Next() {
		var item IncomingTeamInvite
		if err := rows.Scan(
			&item.Invite.ID, &item.Invite.TeamID, &item.Invite.Email, &item.Invite.Role, &item.Invite.Status, &item.Invite.TokenHash, &item.Invite.InvitedBy, &item.Invite.AcceptedBy,
			&item.Invite.ExpiresAt, &item.Invite.AcceptedAt, &item.Invite.DeclinedAt, &item.Invite.CancelledAt, &item.Invite.LastSentAt, &item.Invite.CreatedAt, &item.Invite.UpdatedAt,
			&item.Team.ID, &item.Team.Name, &item.Team.OwnerUserID, &item.Team.CreatedBy,
		); err != nil {
			return nil, fmt.Errorf("scan incoming invite: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate incoming invites: %w", err)
	}
	return out, nil
}

// MarkInviteAccepted flips the invite to status='accepted' and stamps
// accepted_at / accepted_by. ErrNotFound when no row updated (e.g. another
// caller already moved it to a terminal state).
func (r *TeamRepo) MarkInviteAccepted(ctx context.Context, q Querier, id, acceptedBy uuid.UUID, at time.Time) error {
	const sql = `
UPDATE team_invites
SET status = 'accepted', accepted_at = $2, accepted_by = $3, updated_at = now()
WHERE id = $1 AND status = 'pending'`
	tag, err := q.Exec(ctx, sql, id, at, acceptedBy)
	if err != nil {
		return fmt.Errorf("accept team invite: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkInviteDeclined flips the invite to status='declined'.
func (r *TeamRepo) MarkInviteDeclined(ctx context.Context, q Querier, id uuid.UUID, at time.Time) error {
	const sql = `
UPDATE team_invites
SET status = 'declined', declined_at = $2, updated_at = now()
WHERE id = $1 AND status = 'pending'`
	tag, err := q.Exec(ctx, sql, id, at)
	if err != nil {
		return fmt.Errorf("decline team invite: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkInviteCancelled flips the invite to status='cancelled'.
func (r *TeamRepo) MarkInviteCancelled(ctx context.Context, q Querier, id uuid.UUID, at time.Time) error {
	const sql = `
UPDATE team_invites
SET status = 'cancelled', cancelled_at = $2, updated_at = now()
WHERE id = $1 AND status = 'pending'`
	tag, err := q.Exec(ctx, sql, id, at)
	if err != nil {
		return fmt.Errorf("cancel team invite: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
