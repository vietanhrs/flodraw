package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// TeamService owns the team membership and invite use cases described in
// docs/technical-design.md "Identity, Auth, And Team Access". All
// mutating actions are owner-only; reads (listing members) are any-member.
type TeamService struct {
	cfg    *config.Config
	logger *slog.Logger
	pool   *pgxpool.Pool
	teams  *repository.TeamRepo
	users  *repository.UserRepo
}

// NewTeamService wires deps.
func NewTeamService(
	cfg *config.Config,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	teams *repository.TeamRepo,
	users *repository.UserRepo,
) *TeamService {
	return &TeamService{cfg: cfg, logger: logger, pool: pool, teams: teams, users: users}
}

// InviteOutcomeKind is the high-level result of POST /v1/teams/{id}/members.
type InviteOutcomeKind int

const (
	// InviteCreated means a fresh invite row was inserted.
	InviteCreated InviteOutcomeKind = iota
	// InviteRefreshed means an existing pending invite was resent (token
	// rotated, expiry extended, role updated if requested).
	InviteRefreshed
	// MemberAlreadyExists means the email already resolves to a current
	// team member; no invite row is created and no email is sent.
	MemberAlreadyExists
)

// InviteOutcome is the result of POST /v1/teams/{id}/members.
//
// RawToken is a DEV/TEST hook only: it's the un-hashed invite token,
// populated when an invite row was created or refreshed so tests can
// drive the accept/decline endpoints without round-tripping through a
// mailbox. When the production mailer ships, the token will leave via
// email and this field will stop being populated on the wire. No HTTP
// handler ever returns RawToken to clients — handlers consume it for
// the mailer (when one exists) and discard it otherwise.
type InviteOutcome struct {
	Kind   InviteOutcomeKind
	Invite *repository.TeamInvite
	// RawToken — see struct docstring; not for client responses.
	RawToken string
}

// ListMembers returns every team member. Any team member can read.
func (s *TeamService) ListMembers(ctx context.Context, teamID, actorID uuid.UUID) ([]repository.TeamMember, error) {
	if _, err := s.authzMember(ctx, teamID, actorID); err != nil {
		return nil, err
	}
	return s.teams.ListMembers(ctx, s.pool, teamID)
}

// UpdateMemberRole changes a member's role. Owner-only; the role enum is
// editor|viewer and the owner row itself cannot be modified.
func (s *TeamService) UpdateMemberRole(ctx context.Context, teamID, userID uuid.UUID, role string, actorID uuid.UUID) (*repository.TeamMember, error) {
	if err := s.requireOwner(ctx, teamID, actorID); err != nil {
		return nil, err
	}
	if role != "editor" && role != "viewer" {
		return nil, ErrInvalidInput
	}
	target, err := s.teams.GetMember(ctx, s.pool, teamID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrTeamNotFound
		}
		return nil, err
	}
	if target.Role == "owner" {
		return nil, ErrCannotModifyOwner
	}
	if err := s.teams.UpdateMemberRole(ctx, s.pool, teamID, userID, role); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrTeamNotFound
		}
		return nil, fmt.Errorf("update member role: %w", err)
	}
	updated, err := s.teams.GetMember(ctx, s.pool, teamID, userID)
	if err != nil {
		return nil, fmt.Errorf("reload member: %w", err)
	}
	return &updated, nil
}

// RemoveMember deletes the team_members row. Owner-only; the owner row
// itself cannot be removed via this endpoint per design L259.
func (s *TeamService) RemoveMember(ctx context.Context, teamID, userID, actorID uuid.UUID) error {
	if err := s.requireOwner(ctx, teamID, actorID); err != nil {
		return err
	}
	target, err := s.teams.GetMember(ctx, s.pool, teamID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrTeamNotFound
		}
		return err
	}
	if target.Role == "owner" {
		return ErrCannotModifyOwner
	}
	if err := s.teams.RemoveMember(ctx, s.pool, teamID, userID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrTeamNotFound
		}
		return fmt.Errorf("remove team member: %w", err)
	}
	return nil
}

// InviteInput is the validated input for POST /v1/teams/{id}/members.
type InviteInput struct {
	Email string
	Role  string
}

// Invite creates or refreshes a pending invite for the given email. Owner
// only. The actor's email must be verified (design L178). If the email
// already resolves to a current team member the call is a no-op and the
// outcome reports MemberAlreadyExists.
func (s *TeamService) Invite(ctx context.Context, teamID uuid.UUID, in InviteInput, actorID uuid.UUID) (*InviteOutcome, error) {
	if err := s.requireOwner(ctx, teamID, actorID); err != nil {
		return nil, err
	}
	if err := s.requireVerifiedEmail(ctx, actorID); err != nil {
		return nil, err
	}
	// OpenAPI enum is [editor, viewer]; "owner" and anything else are
	// invalid input — same HTTP shape, no need to distinguish.
	if in.Role != "editor" && in.Role != "viewer" {
		return nil, ErrInvalidInput
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return nil, ErrInvalidInput
	}

	// Already a member? No invite needed. Email match is case-insensitive
	// because users.email is CITEXT.
	if user, err := s.users.GetUserByEmail(ctx, s.pool, email); err == nil {
		if _, mErr := s.teams.GetMembership(ctx, s.pool, teamID, user.ID); mErr == nil {
			return &InviteOutcome{Kind: MemberAlreadyExists}, nil
		} else if !errors.Is(mErr, repository.ErrNotFound) {
			return nil, mErr
		}
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}

	rawToken, tokenHash, err := auth.GenerateSessionToken()
	if err != nil {
		return nil, fmt.Errorf("generate invite token: %w", err)
	}
	expiresAt := time.Now().UTC().Add(s.cfg.Auth.InviteTTL)

	// Refresh in place if a pending invite exists for the same (team,
	// email) — this includes expired pending rows per design L186.
	if existing, err := s.teams.GetPendingInviteForEmail(ctx, s.pool, teamID, email); err == nil {
		refreshed, err := s.teams.RefreshPendingInvite(ctx, s.pool, repository.RefreshInviteInput{
			ID: existing.ID, TokenHash: tokenHash, Role: in.Role, ExpiresAt: expiresAt,
		})
		if err != nil {
			return nil, fmt.Errorf("refresh invite: %w", err)
		}
		s.logger.InfoContext(ctx, "invite token issued (refreshed)",
			slog.String("invite_id", refreshed.ID.String()),
			slog.String("team_id", teamID.String()))
		return &InviteOutcome{Kind: InviteRefreshed, Invite: &refreshed, RawToken: rawToken}, nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}

	created, err := s.teams.CreateInvite(ctx, s.pool, repository.CreateInviteInput{
		TeamID: teamID, Email: email, Role: in.Role,
		TokenHash: tokenHash, InvitedBy: actorID, ExpiresAt: expiresAt,
	})
	if err != nil {
		if errors.Is(err, repository.ErrUniqueViolation) {
			// Concurrent invite for the same (team, email) won the
			// race on partial unique idx_team_invites_open_email.
			// Recover into the refresh branch so the caller still
			// gets a clean 202 instead of a 500.
			return s.recoverConcurrentInvite(ctx, teamID, email, in.Role, expiresAt, tokenHash, rawToken)
		}
		return nil, fmt.Errorf("create invite: %w", err)
	}
	s.logger.InfoContext(ctx, "invite token issued",
		slog.String("invite_id", created.ID.String()),
		slog.String("team_id", teamID.String()))
	return &InviteOutcome{Kind: InviteCreated, Invite: &created, RawToken: rawToken}, nil
}

// recoverConcurrentInvite handles the rare unique-violation race in Invite
// by reading back the pending row that the racing caller inserted and
// refreshing it with this caller's token + role + expiry. Mirrors the
// "refresh existing pending invite" branch in Invite.
func (s *TeamService) recoverConcurrentInvite(ctx context.Context, teamID uuid.UUID, email, role string, expiresAt time.Time, tokenHash, rawToken string) (*InviteOutcome, error) {
	existing, err := s.teams.GetPendingInviteForEmail(ctx, s.pool, teamID, email)
	if err != nil {
		// Vanishingly unlikely: the racing row was already moved out
		// of pending before we could read it back. Surface as a clean
		// 409 rather than 500.
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInviteNotPending
		}
		return nil, fmt.Errorf("recover concurrent invite: %w", err)
	}
	refreshed, err := s.teams.RefreshPendingInvite(ctx, s.pool, repository.RefreshInviteInput{
		ID: existing.ID, TokenHash: tokenHash, Role: role, ExpiresAt: expiresAt,
	})
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInviteNotPending
		}
		return nil, fmt.Errorf("recover concurrent invite refresh: %w", err)
	}
	s.logger.InfoContext(ctx, "invite token issued (recovered from race)",
		slog.String("invite_id", refreshed.ID.String()),
		slog.String("team_id", teamID.String()))
	return &InviteOutcome{Kind: InviteRefreshed, Invite: &refreshed, RawToken: rawToken}, nil
}

// ListInvites returns pending invites for the team. Owner only.
func (s *TeamService) ListInvites(ctx context.Context, teamID, actorID uuid.UUID) ([]repository.TeamInvite, error) {
	if err := s.requireOwner(ctx, teamID, actorID); err != nil {
		return nil, err
	}
	return s.teams.ListPendingInvitesByTeam(ctx, s.pool, teamID)
}

// ListIncomingInvites returns non-expired pending invites addressed to the
// authenticated user's verified email.
func (s *TeamService) ListIncomingInvites(ctx context.Context, actorID uuid.UUID) ([]repository.IncomingTeamInvite, error) {
	user, err := s.users.GetUserByID(ctx, s.pool, actorID)
	if err != nil {
		return nil, fmt.Errorf("load actor: %w", err)
	}
	if user.EmailVerifiedAt == nil {
		return nil, ErrEmailNotVerified
	}
	return s.teams.ListPendingIncomingInvites(ctx, s.pool, user.Email)
}

// CancelInvite cancels a pending invite. Owner only. Cancelling a
// non-pending invite returns ErrInviteNotPending (the invite is final).
func (s *TeamService) CancelInvite(ctx context.Context, teamID, inviteID, actorID uuid.UUID) error {
	if err := s.requireOwner(ctx, teamID, actorID); err != nil {
		return err
	}
	inv, err := s.teams.GetInviteByID(ctx, s.pool, inviteID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrInviteNotFound
		}
		return err
	}
	if inv.TeamID != teamID {
		return ErrInviteNotFound
	}
	if inv.Status != "pending" {
		return ErrInviteNotPending
	}
	if err := s.teams.MarkInviteCancelled(ctx, s.pool, inviteID, time.Now().UTC()); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrInviteNotPending
		}
		return err
	}
	return nil
}

// ResendInvite refreshes an existing pending invite (extends expires_at,
// bumps last_sent_at, rotates the token). Owner only. Resend on a
// non-pending invite returns ErrInviteNotPending — per OpenAPI 409.
// Terminal invites require creating a brand-new row via Invite.
func (s *TeamService) ResendInvite(ctx context.Context, teamID, inviteID, actorID uuid.UUID) (*InviteOutcome, error) {
	if err := s.requireOwner(ctx, teamID, actorID); err != nil {
		return nil, err
	}
	inv, err := s.teams.GetInviteByID(ctx, s.pool, inviteID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInviteNotFound
		}
		return nil, err
	}
	if inv.TeamID != teamID {
		return nil, ErrInviteNotFound
	}
	if inv.Status != "pending" {
		return nil, ErrInviteNotPending
	}
	rawToken, tokenHash, err := auth.GenerateSessionToken()
	if err != nil {
		return nil, fmt.Errorf("generate invite token: %w", err)
	}
	refreshed, err := s.teams.RefreshPendingInvite(ctx, s.pool, repository.RefreshInviteInput{
		ID: inviteID, TokenHash: tokenHash, ExpiresAt: time.Now().UTC().Add(s.cfg.Auth.InviteTTL),
		// Role left empty: resend preserves the existing role.
	})
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInviteNotPending
		}
		return nil, fmt.Errorf("resend invite: %w", err)
	}
	s.logger.InfoContext(ctx, "invite token issued (resent)",
		slog.String("invite_id", refreshed.ID.String()),
		slog.String("team_id", teamID.String()))
	return &InviteOutcome{Kind: InviteRefreshed, Invite: &refreshed, RawToken: rawToken}, nil
}

// AcceptInvite resolves an invite token to a pending invite, validates
// that the authenticated user's verified email matches the invite, and
// joins them to the team. Returns the team they joined.
//
// Stable error contract (per OpenAPI):
//   - token unknown                     → ErrInviteNotFound (404)
//   - token past expires_at             → ErrInviteTokenExpired (410)
//   - status != pending                 → ErrInviteNotPending (409)
//   - user email not verified           → ErrEmailNotVerified (403)
//   - user verified email != invite     → ErrInviteEmailMismatch (400)
func (s *TeamService) AcceptInvite(ctx context.Context, rawToken string, actorID uuid.UUID) (*repository.Team, error) {
	inv, err := s.lookupInviteForAction(ctx, rawToken)
	if err != nil {
		return nil, err
	}
	user, err := s.users.GetUserByID(ctx, s.pool, actorID)
	if err != nil {
		return nil, fmt.Errorf("load actor: %w", err)
	}
	if user.EmailVerifiedAt == nil {
		return nil, ErrEmailNotVerified
	}
	// Both sides are normalized at write time (normalizeEmail for
	// users.email; same normalization for invite email). EqualFold is
	// belt-and-suspenders for Postgres CITEXT semantics.
	if !strings.EqualFold(user.Email, inv.Email) {
		return nil, ErrInviteEmailMismatch
	}

	var team repository.Team
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.teams.MarkInviteAccepted(ctx, tx, inv.ID, user.ID, time.Now().UTC()); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return ErrInviteNotPending
			}
			return err
		}
		if err := s.teams.AddMember(ctx, tx, inv.TeamID, user.ID, inv.Role); err != nil {
			if errors.Is(err, repository.ErrUniqueViolation) {
				// Already a member — invite acceptance is idempotent
				// against re-adds (race between two parallel accepts
				// or a re-issued invite for a member who left and
				// rejoined).
				return nil
			}
			return err
		}
		t, err := s.teams.GetTeamByID(ctx, tx, inv.TeamID)
		if err != nil {
			return err
		}
		team = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &team, nil
}

// AcceptIncomingInvite accepts a listed incoming invite by id. The invite id
// alone is not enough to join a team: this still validates the session user's
// verified email against the invite email before adding the member.
func (s *TeamService) AcceptIncomingInvite(ctx context.Context, inviteID, actorID uuid.UUID) (*repository.Team, error) {
	user, err := s.users.GetUserByID(ctx, s.pool, actorID)
	if err != nil {
		return nil, fmt.Errorf("load actor: %w", err)
	}
	inv, err := s.teams.GetInviteByID(ctx, s.pool, inviteID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInviteNotFound
		}
		return nil, err
	}
	now := time.Now().UTC()
	if err := s.validateAcceptable(inv, user, now); err != nil {
		return nil, err
	}

	var team repository.Team
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.teams.MarkInviteAccepted(ctx, tx, inv.ID, user.ID, now); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return ErrInviteNotPending
			}
			return err
		}
		if err := s.teams.AddMember(ctx, tx, inv.TeamID, user.ID, inv.Role); err != nil {
			if !errors.Is(err, repository.ErrUniqueViolation) {
				return err
			}
		}
		t, err := s.teams.GetTeamByID(ctx, tx, inv.TeamID)
		if err != nil {
			return err
		}
		team = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &team, nil
}

// AcceptInviteByHash is the variant used when the auth/verification flow
// already has the SHA-256 hash of the raw token (because the raw token was
// only ever stored as a hash on the email_verification_tokens row). The
// rules are the same as AcceptInvite. The user is reloaded inside so the
// caller cannot accidentally pass a stale user struct that bypasses the
// email-verified / email-match checks.
func (s *TeamService) AcceptInviteByHash(ctx context.Context, q repository.Querier, tokenHash string, userID uuid.UUID, now time.Time) (*repository.Team, error) {
	inv, err := s.teams.GetInviteByTokenHash(ctx, q, tokenHash)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInviteNotFound
		}
		return nil, fmt.Errorf("load invite by token: %w", err)
	}
	user, err := s.users.GetUserByID(ctx, q, userID)
	if err != nil {
		return nil, fmt.Errorf("load user for invite accept: %w", err)
	}
	if err := s.validateAcceptable(inv, user, now); err != nil {
		return nil, err
	}
	if err := s.teams.MarkInviteAccepted(ctx, q, inv.ID, user.ID, now); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInviteNotPending
		}
		return nil, fmt.Errorf("mark invite accepted: %w", err)
	}
	if err := s.teams.AddMember(ctx, q, inv.TeamID, user.ID, inv.Role); err != nil {
		if !errors.Is(err, repository.ErrUniqueViolation) {
			return nil, fmt.Errorf("add team member: %w", err)
		}
	}
	t, err := s.teams.GetTeamByID(ctx, q, inv.TeamID)
	if err != nil {
		return nil, fmt.Errorf("load team after accept: %w", err)
	}
	return &t, nil
}

// DeclineInvite marks the invite declined. No session required — the body
// token authorizes the action per OpenAPI.
func (s *TeamService) DeclineInvite(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return ErrInviteNotFound
	}
	hash := auth.HashSessionToken(rawToken)
	inv, err := s.teams.GetInviteByTokenHash(ctx, s.pool, hash)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrInviteNotFound
		}
		return err
	}
	if inv.Status != "pending" {
		return ErrInviteNotPending
	}
	now := time.Now().UTC()
	if !inv.ExpiresAt.After(now) {
		return ErrInviteTokenExpired
	}
	if err := s.teams.MarkInviteDeclined(ctx, s.pool, inv.ID, now); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrInviteNotPending
		}
		return err
	}
	return nil
}

// ValidateInviteForSignup is called by AuthService.Signup when the signup
// payload carries an inviteToken claim. It checks the invite is acceptable
// in principle (not expired, not terminal) and that the invite email
// matches the signup email. Returning a clean error here lets signup fail
// with the documented 400 codes (invite_email_mismatch / _token_expired /
// _not_pending) before any user row is written.
//
// The caller passes the *raw* invite token; the hash is derived here so
// callers can't accidentally pass a hash and get a false "not found".
func (s *TeamService) ValidateInviteForSignup(ctx context.Context, rawToken, signupEmail string) (*repository.TeamInvite, error) {
	if rawToken == "" {
		return nil, nil
	}
	hash := auth.HashSessionToken(rawToken)
	inv, err := s.teams.GetInviteByTokenHash(ctx, s.pool, hash)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Per design L179 unknown signup tokens surface as
			// invite_token_expired so we don't leak whether the
			// token ever existed.
			return nil, ErrInviteTokenExpired
		}
		return nil, err
	}
	if inv.Status != "pending" {
		return nil, ErrInviteNotPending
	}
	if !inv.ExpiresAt.After(time.Now().UTC()) {
		return nil, ErrInviteTokenExpired
	}
	// signupEmail is the raw user input here; the AuthService caller
	// has already passed it through normalizeEmail before invoking us.
	if !strings.EqualFold(signupEmail, inv.Email) {
		return nil, ErrInviteEmailMismatch
	}
	return &inv, nil
}

// ----- helpers -----

func (s *TeamService) authzMember(ctx context.Context, teamID, userID uuid.UUID) (string, error) {
	role, err := s.teams.GetMembership(ctx, s.pool, teamID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", ErrForbidden
		}
		return "", err
	}
	return role, nil
}

func (s *TeamService) requireOwner(ctx context.Context, teamID, userID uuid.UUID) error {
	role, err := s.authzMember(ctx, teamID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return ErrForbidden
	}
	return nil
}

func (s *TeamService) requireVerifiedEmail(ctx context.Context, userID uuid.UUID) error {
	user, err := s.users.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return fmt.Errorf("load actor: %w", err)
	}
	if user.EmailVerifiedAt == nil {
		return ErrEmailNotVerified
	}
	return nil
}

// lookupInviteForAction resolves a raw invite token to a still-acceptable
// pending invite. Returns ErrInviteNotFound for unknown tokens,
// ErrInviteNotPending for terminal invites, ErrInviteTokenExpired for
// past-expiry invites. Callers do the user-side checks separately.
func (s *TeamService) lookupInviteForAction(ctx context.Context, rawToken string) (*repository.TeamInvite, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, ErrInviteNotFound
	}
	hash := auth.HashSessionToken(rawToken)
	inv, err := s.teams.GetInviteByTokenHash(ctx, s.pool, hash)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInviteNotFound
		}
		return nil, fmt.Errorf("load invite by token: %w", err)
	}
	if inv.Status != "pending" {
		return nil, ErrInviteNotPending
	}
	if !inv.ExpiresAt.After(time.Now().UTC()) {
		return nil, ErrInviteTokenExpired
	}
	return &inv, nil
}

func (s *TeamService) validateAcceptable(inv repository.TeamInvite, user repository.User, now time.Time) error {
	if inv.Status != "pending" {
		return ErrInviteNotPending
	}
	if !inv.ExpiresAt.After(now) {
		return ErrInviteTokenExpired
	}
	if user.EmailVerifiedAt == nil {
		return ErrEmailNotVerified
	}
	if !strings.EqualFold(user.Email, inv.Email) {
		return ErrInviteEmailMismatch
	}
	return nil
}
