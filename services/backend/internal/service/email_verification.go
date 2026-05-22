package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// EmailVerificationService owns send-and-confirm flows for email
// verification.
type EmailVerificationService struct {
	cfg         *config.Config
	logger      *slog.Logger
	pool        *pgxpool.Pool
	users       *repository.UserRepo
	verifs      *repository.EmailVerificationRepo
	emailSender VerificationEmailSender
	// inviteAcceptor is wired by SetInviteAcceptor to break the
	// EmailVerificationService ↔ TeamService cycle. Held atomically so
	// the setter and the per-request Confirm reads are correctly
	// synchronised; when unset, Confirm just logs and discards the
	// stored invite claim.
	inviteAcceptor atomic.Pointer[inviteAcceptorHolder]
}

// inviteAcceptorHolder boxes the interface so atomic.Pointer can hold
// arbitrary InviteAcceptor implementations.
type inviteAcceptorHolder struct {
	v InviteAcceptor
}

// InviteAcceptor is the subset of TeamService used to auto-accept the
// stored invite claim after email verification succeeds. Pulled out so
// EmailVerificationService does not take a hard dependency on TeamService.
type InviteAcceptor interface {
	AcceptInviteByHash(ctx context.Context, q repository.Querier, tokenHash string, userID uuid.UUID, now time.Time) (*repository.Team, error)
}

// NewEmailVerificationService wires the deps.
func NewEmailVerificationService(
	cfg *config.Config,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	users *repository.UserRepo,
	verifs *repository.EmailVerificationRepo,
	emailSender VerificationEmailSender,
) *EmailVerificationService {
	return &EmailVerificationService{
		cfg: cfg, logger: logger, pool: pool, users: users, verifs: verifs,
		emailSender: emailSender,
	}
}

// SetInviteAcceptor wires the invite acceptor after construction. When
// nil, a stored invite claim is logged and discarded (the pre-step-9
// behavior). When set, the claim is auto-accepted on successful
// verification; per design L187 a failed acceptance does not roll back
// the verification.
//
// Stored atomically so it is safe to call before or after the service
// is handling requests.
func (s *EmailVerificationService) SetInviteAcceptor(a InviteAcceptor) {
	if a == nil {
		s.inviteAcceptor.Store(nil)
		return
	}
	s.inviteAcceptor.Store(&inviteAcceptorHolder{v: a})
}

// inviteAcceptorOrNil returns the wired acceptor, or nil if none is set.
func (s *EmailVerificationService) inviteAcceptorOrNil() InviteAcceptor {
	if h := s.inviteAcceptor.Load(); h != nil {
		return h.v
	}
	return nil
}

// Send creates a fresh verification token for the user's current email.
// No-op if the user is already verified (caller returns 202 anyway).
// Returns the raw token so tests can complete the flow.
func (s *EmailVerificationService) Send(ctx context.Context, userID uuid.UUID) (string, error) {
	user, err := s.users.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", ErrSessionNotFound
		}
		return "", fmt.Errorf("lookup user: %w", err)
	}
	if user.EmailVerifiedAt != nil {
		s.logger.InfoContext(ctx, "verification skipped: already verified", slog.String("user_id", user.ID.String()))
		return "", nil
	}
	token, hash, err := auth.GenerateSessionToken()
	if err != nil {
		return "", fmt.Errorf("generate verification token: %w", err)
	}
	_, err = s.verifs.CreateToken(ctx, s.pool, repository.EmailVerificationToken{
		UserID:    user.ID,
		Email:     user.Email,
		TokenHash: hash,
		ExpiresAt: time.Now().UTC().Add(s.cfg.Auth.VerificationTTL),
	})
	if err != nil {
		return "", fmt.Errorf("create verification token: %w", err)
	}
	if err := s.SendSignupVerification(ctx, user, token); err != nil {
		return "", err
	}
	return token, nil
}

// SendSignupVerification delivers the already-created signup verification
// token. Signup creates this token in the same transaction as the user/session
// so the user cannot be emailed a token for a rolled-back account.
func (s *EmailVerificationService) SendSignupVerification(ctx context.Context, user repository.User, rawToken string) error {
	if user.EmailVerifiedAt != nil || rawToken == "" {
		return nil
	}
	if s.emailSender == nil {
		s.logger.InfoContext(ctx, "verification email skipped: sender not configured", slog.String("user_id", user.ID.String()))
		return nil
	}
	if err := s.emailSender.SendVerificationEmail(ctx, user.Email, user.DisplayName, rawToken); err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "verification token issued", slog.String("user_id", user.ID.String()))
	return nil
}

// Confirm consumes the verification token and marks the user verified. The
// optional invite token claim is logged for now; team-invite acceptance is
// wired in step 9.
//
// Token state is split into three sentinels so the HTTP layer can return
// the stable error codes the OpenAPI documents for the 410 response:
// verification_token_invalid (no such token), verification_token_consumed
// (already used), verification_token_expired (past expires_at).
func (s *EmailVerificationService) Confirm(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return ErrVerificationTokenInvalid
	}
	hash := auth.HashSessionToken(rawToken)

	now := time.Now().UTC()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tok, err := s.verifs.GetTokenByHash(ctx, tx, hash)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return ErrVerificationTokenInvalid
			}
			return fmt.Errorf("lookup verification token: %w", err)
		}
		// Order matters: a token that was consumed and is now also expired
		// should surface "consumed" because resend/retry UX differs — the
		// client should request a new token, not assume the same one will
		// work after a clock fix.
		if tok.ConsumedAt != nil {
			return ErrVerificationTokenConsumed
		}
		if !tok.ExpiresAt.After(now) {
			return ErrVerificationTokenExpired
		}
		if err := s.verifs.MarkConsumed(ctx, tx, tok.ID, now); err != nil {
			return fmt.Errorf("mark verification consumed: %w", err)
		}
		if err := s.users.MarkEmailVerified(ctx, tx, tok.UserID, now); err != nil && !errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("mark email verified: %w", err)
		}
		if acceptor := s.inviteAcceptorOrNil(); tok.PendingInviteTokenHash != nil && acceptor != nil {
			// Per design L187, verification must succeed even if
			// the stored invite claim can no longer be accepted.
			// Use a subtransaction so an unexpected SQL fault in
			// AcceptInviteByHash rolls back only the invite work,
			// not the verification commit.
			sub, berr := tx.Begin(ctx)
			if berr != nil {
				s.logInviteClaimDiscarded(ctx, tok.UserID, berr)
			} else {
				_, ierr := acceptor.AcceptInviteByHash(ctx, sub, *tok.PendingInviteTokenHash, tok.UserID, now)
				if ierr != nil {
					_ = sub.Rollback(ctx)
					s.logInviteClaimDiscarded(ctx, tok.UserID, ierr)
				} else if cerr := sub.Commit(ctx); cerr != nil {
					s.logInviteClaimDiscarded(ctx, tok.UserID, cerr)
				}
			}
		}
		return nil
	})
}

// logInviteClaimDiscarded emits a low-cardinality log line for the
// design-L187 swallow path. The message string is stable; the reason
// attribute classifies expected failures so dashboards can group by it.
func (s *EmailVerificationService) logInviteClaimDiscarded(ctx context.Context, userID uuid.UUID, err error) {
	reason := "internal"
	switch {
	case errors.Is(err, ErrInviteNotFound):
		reason = "token_unknown"
	case errors.Is(err, ErrInviteTokenExpired):
		reason = "token_expired"
	case errors.Is(err, ErrInviteNotPending):
		reason = "not_pending"
	case errors.Is(err, ErrInviteEmailMismatch):
		reason = "email_mismatch"
	case errors.Is(err, ErrEmailNotVerified):
		reason = "email_not_verified"
	}
	s.logger.InfoContext(ctx, "invite claim discarded after verification",
		slog.String("user_id", userID.String()),
		slog.String("reason", reason),
		slog.Any("error", err))
}
