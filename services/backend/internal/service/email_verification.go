package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// EmailVerificationService owns send-and-confirm flows for email
// verification. Email delivery itself is stubbed: Send returns the raw token
// so dev/test can confirm; production wires a mailer in a later step.
type EmailVerificationService struct {
	cfg    *config.Config
	logger *slog.Logger
	pool   *pgxpool.Pool
	users  *repository.UserRepo
	verifs *repository.EmailVerificationRepo
}

// NewEmailVerificationService wires the deps.
func NewEmailVerificationService(
	cfg *config.Config,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	users *repository.UserRepo,
	verifs *repository.EmailVerificationRepo,
) *EmailVerificationService {
	return &EmailVerificationService{cfg: cfg, logger: logger, pool: pool, users: users, verifs: verifs}
}

// Send creates a fresh verification token for the user's current email.
// No-op if the user is already verified (caller returns 202 anyway).
// Returns the raw token so dev/test can complete the flow; the logger gets
// the user id but never the token.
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
	s.logger.InfoContext(ctx, "verification token issued", slog.String("user_id", user.ID.String()))
	return token, nil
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
		if tok.PendingInviteTokenHash != nil {
			s.logger.InfoContext(ctx, "invite claim pending — acceptance lands in step 9",
				slog.String("user_id", tok.UserID.String()))
		}
		return nil
	})
}
