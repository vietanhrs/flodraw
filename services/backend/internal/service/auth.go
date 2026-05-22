package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/semaphore"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// AuthService orchestrates signup, login, logout, session loading, and CSRF
// issuance. It is the only place that knows how the user/team/session rows
// must be created together to satisfy the deferred owner-membership trigger.
//
// hashSem caps how many argon2id Hash/Verify calls can run at once. Each
// call holds MemoryKiB resident and runs Parallelism worker threads, so a
// burst of concurrent logins would otherwise OOM or thrash CPU. Excess
// callers block on Acquire bounded by the request ctx and bail out
// cleanly if the timeout fires.
type AuthService struct {
	cfg         *config.Config
	logger      *slog.Logger
	pool        *pgxpool.Pool
	users       *repository.UserRepo
	identities  *repository.UserIdentityRepo
	teams       *repository.TeamRepo
	sessions    *repository.SessionRepo
	verifs      *repository.EmailVerificationRepo
	oauthStates *repository.OAuthStateRepo
	// inviteLookup is wired by SetInviteLookup after construction to
	// break the AuthService ↔ TeamService cycle. Stored atomically so
	// the publish from setup-time main and the loads from request-time
	// goroutines are correctly synchronised; before the setter fires,
	// the holder is nil and Signup ignores any invite claim.
	inviteLookup atomic.Pointer[inviteLookupHolder]
	csrf         *auth.CSRF
	googleOAuth  GoogleOAuthProvider
	hashParams   auth.HashParams
	hashSem      *semaphore.Weighted
}

// inviteLookupHolder boxes the interface so atomic.Pointer can publish
// arbitrary InviteLookup implementations without atomic.Value's type
// stability constraint.
type inviteLookupHolder struct {
	v InviteLookup
}

// InviteLookup is the subset of TeamService that AuthService needs to
// validate an inviteToken claim on signup without taking a hard dependency
// on the full team service. The team service implements this interface.
type InviteLookup interface {
	ValidateInviteForSignup(ctx context.Context, rawToken, signupEmail string) (*repository.TeamInvite, error)
	AcceptInviteByHash(ctx context.Context, q repository.Querier, tokenHash string, userID uuid.UUID, now time.Time) (*repository.Team, error)
}

// NewAuthService wires repository and primitive dependencies.
func NewAuthService(
	cfg *config.Config,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	users *repository.UserRepo,
	identities *repository.UserIdentityRepo,
	teams *repository.TeamRepo,
	sessions *repository.SessionRepo,
	verifs *repository.EmailVerificationRepo,
	oauthStates *repository.OAuthStateRepo,
	csrf *auth.CSRF,
) *AuthService {
	concurrency := cfg.Auth.Argon2.HashConcurrency
	if concurrency < 1 {
		// config.validate enforces >= 1, but guard against tests or
		// future callers that build a Config by hand without going
		// through Load.
		concurrency = 1
	}
	return &AuthService{
		cfg:         cfg,
		logger:      logger,
		pool:        pool,
		users:       users,
		identities:  identities,
		teams:       teams,
		sessions:    sessions,
		verifs:      verifs,
		oauthStates: oauthStates,
		csrf:        csrf,
		googleOAuth: NewDefaultGoogleOAuthProvider(cfg.Auth.Google),
		hashParams: auth.HashParams{
			MemoryKiB:   cfg.Auth.Argon2.MemoryKiB,
			Iterations:  cfg.Auth.Argon2.Iterations,
			Parallelism: cfg.Auth.Argon2.Parallelism,
			SaltLen:     cfg.Auth.Argon2.SaltLen,
			KeyLen:      cfg.Auth.Argon2.KeyLen,
		},
		hashSem: semaphore.NewWeighted(int64(concurrency)),
	}
}

// SetGoogleOAuthProvider replaces the Google provider. Tests use this to avoid
// network calls; production uses the default provider created from config.
func (s *AuthService) SetGoogleOAuthProvider(provider GoogleOAuthProvider) {
	s.googleOAuth = provider
}

// hashPassword wraps auth.HashPassword in the semaphore so concurrent
// signups cannot oversubscribe argon2id memory. Returns ctx.Err() if the
// caller is cancelled while waiting for a slot.
func (s *AuthService) hashPassword(ctx context.Context, password string) (string, error) {
	if err := s.hashSem.Acquire(ctx, 1); err != nil {
		return "", err
	}
	defer s.hashSem.Release(1)
	return auth.HashPassword(password, s.hashParams)
}

// verifyPassword wraps auth.VerifyPassword in the semaphore. The dummy
// verify in Login (used to equalize timing for unknown emails) also
// passes through this gate so an attacker spraying unknown emails
// cannot bypass the cap.
func (s *AuthService) verifyPassword(ctx context.Context, password, encoded string) (bool, error) {
	if err := s.hashSem.Acquire(ctx, 1); err != nil {
		return false, err
	}
	defer s.hashSem.Release(1)
	return auth.VerifyPassword(password, encoded)
}

// dummyVerifyForTiming runs argon2 against auth.DummyHash to keep the
// "unknown email" / "OAuth-only account" / "malformed email" branches
// indistinguishable, by latency, from the real verify path.
//
// Two important rules for callers:
//
//  1. Surface ctx.Canceled / ctx.DeadlineExceeded — they mean the
//     request blocked past its deadline while queued on the hash
//     semaphore. The real-password branch in Login propagates the
//     same error, so the dummy branches MUST do the same; otherwise
//     a timeout flood looks like ErrInvalidCredentials on unknown
//     emails but like a ctx error on real ones, which (a) breaks the
//     timing-equalisation contract the dummy hash exists for and
//     (b) lies to the caller about what actually happened.
//
//  2. Swallow any other VerifyPassword error (only possible if
//     auth.DummyHash were ever malformed — it is a const today).
//     The dummy result is never compared, so a non-ctx failure must
//     not leak as a 500 from a path whose whole purpose is to look
//     boring.
func (s *AuthService) dummyVerifyForTiming(ctx context.Context, password string) error {
	_, err := s.verifyPassword(ctx, password, auth.DummyHash)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

// SetInviteLookup wires the invite validator after construction. It is
// optional: when nil, signup ignores the inviteToken claim (the same
// behavior as the original implementation). Step 9 wires the team service
// here so signup rejects bad invite claims with the documented 400 codes.
//
// Stored atomically so it is safe to call from any goroutine before or
// after the service is handling requests.
func (s *AuthService) SetInviteLookup(lookup InviteLookup) {
	if lookup == nil {
		s.inviteLookup.Store(nil)
		return
	}
	s.inviteLookup.Store(&inviteLookupHolder{v: lookup})
}

// inviteLookupOrNil returns the wired InviteLookup, or nil if none has
// been wired yet (Signup treats nil as "skip invite validation").
func (s *AuthService) inviteLookupOrNil() InviteLookup {
	if h := s.inviteLookup.Load(); h != nil {
		return h.v
	}
	return nil
}

// SignupInput is the input to Signup. InviteToken is optional; for step 6 it
// is hashed and stored on the verification token row, but invite acceptance
// happens in step 9 when team invite endpoints land.
type SignupInput struct {
	Email       string
	Password    string
	DisplayName string
	InviteToken *string
}

// SignupResult bundles the outcome of a successful signup.
//
// VerificationToken is a DEV/TEST hook only: when a mailer ships,
// production will deliver the token by email and stop populating this
// field on the wire. Today no HTTP handler returns it in the response —
// handlers ignore the field and tests read it directly via the service
// call. Do NOT add it to any client-facing schema.
type SignupResult struct {
	User             repository.User
	Teams            []repository.UserTeam
	SessionToken     string
	SessionExpiresAt time.Time
	// VerificationToken — see struct docstring; not for client responses.
	VerificationToken string
}

// Signup creates a user + personal team + first session in one transaction.
// It also creates an unconsumed email verification token. Email send is
// stubbed: the raw token is returned for dev/test; production wires a mailer
// in a later step.
//
// Email-enumeration note (S6 in the audit): returning ErrEmailInUse on a
// duplicate address reveals whether that email already has an account.
// This is the same behaviour as most consumer SaaS products and is
// considered an acceptable tradeoff: the alternative (return 202 always
// and email "you already have an account") needs a wired mailer, which
// the project hasn't shipped yet. The per-IP signup rate limiter
// (server.loginRateLimiter, defaults to 10/min) makes large-scale
// enumeration via this endpoint expensive, so the residual risk is
// targeted lookups rather than mass scraping. Revisit when the mailer
// lands.
func (s *AuthService) Signup(ctx context.Context, in SignupInput) (*SignupResult, error) {
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return nil, ErrInvalidInput
	}
	displayName := strings.TrimSpace(in.DisplayName)
	if displayName == "" {
		return nil, ErrInvalidInput
	}
	if len(in.Password) < s.cfg.Auth.PasswordMinLen {
		return nil, ErrInvalidInput
	}

	passwordHash, err := s.hashPassword(ctx, in.Password)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return nil, fmt.Errorf("hash password: %w", err)
	}

	verificationToken, verificationHash, err := auth.GenerateSessionToken()
	if err != nil {
		return nil, fmt.Errorf("generate verification token: %w", err)
	}
	sessionToken, sessionHash, err := auth.GenerateSessionToken()
	if err != nil {
		return nil, fmt.Errorf("generate session token: %w", err)
	}

	var inviteHash *string
	if in.InviteToken != nil && *in.InviteToken != "" {
		// Per design L179, signup rejects an invite token that is
		// expired, not pending, or whose email does not match the
		// signup email — before any user row is written. The hashed
		// claim is stored on the verification token row so the
		// confirm step (after email verification) can auto-accept.
		if lookup := s.inviteLookupOrNil(); lookup != nil {
			if _, err := lookup.ValidateInviteForSignup(ctx, *in.InviteToken, email); err != nil {
				return nil, err
			}
		}
		h := auth.HashSessionToken(*in.InviteToken)
		inviteHash = &h
	}

	result := &SignupResult{VerificationToken: verificationToken}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		userIn := repository.User{
			Email:        email,
			DisplayName:  displayName,
			PasswordHash: &passwordHash,
		}
		user, err := s.users.CreateUser(ctx, tx, userIn)
		if err != nil {
			if errors.Is(err, repository.ErrUniqueViolation) {
				return ErrEmailInUse
			}
			return err
		}

		team, err := s.teams.CreateTeam(ctx, tx, s.cfg.Auth.PersonalTeamName, user.ID, user.ID)
		if err != nil {
			return err
		}
		if err := s.teams.AddMember(ctx, tx, team.ID, user.ID, "owner"); err != nil {
			return err
		}

		now := time.Now().UTC()
		_, err = s.verifs.CreateToken(ctx, tx, repository.EmailVerificationToken{
			UserID:                 user.ID,
			Email:                  email,
			TokenHash:              verificationHash,
			PendingInviteTokenHash: inviteHash,
			ExpiresAt:              now.Add(s.cfg.Auth.VerificationTTL),
		})
		if err != nil {
			return err
		}

		sessionExp := now.Add(s.cfg.Auth.SessionTTL)
		if _, err := s.sessions.CreateSession(ctx, tx, user.ID, sessionHash, sessionExp); err != nil {
			return err
		}

		teams, err := s.teams.ListTeamsForUser(ctx, tx, user.ID)
		if err != nil {
			return err
		}

		result.User = user
		result.Teams = teams
		result.SessionToken = sessionToken
		result.SessionExpiresAt = sessionExp
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrEmailInUse) || errors.Is(err, ErrInvalidInput) {
			return nil, err
		}
		return nil, fmt.Errorf("signup transaction: %w", err)
	}
	return result, nil
}

// LoginInput is the input to Login.
type LoginInput struct {
	Email    string
	Password string
}

// LoginResult bundles the outcome of a successful login.
type LoginResult struct {
	User             repository.User
	Teams            []repository.UserTeam
	SessionToken     string
	SessionExpiresAt time.Time
}

// Login looks up the user by email and verifies the password. On success it
// creates a fresh session. Failure always returns ErrInvalidCredentials —
// callers must not distinguish "no such email" from "wrong password" so
// attackers cannot enumerate registered emails through error messages or
// timing.
func (s *AuthService) Login(ctx context.Context, in LoginInput) (*LoginResult, error) {
	email, err := normalizeEmail(in.Email)
	if err != nil {
		// Still run argon2 against the dummy hash so timing matches the
		// happy path. Goes through the semaphore so attackers cannot
		// bypass the cap by spraying invalid emails. Ctx errors from
		// the semaphore are propagated so this branch behaves like the
		// real-password branch under timeout pressure — see
		// dummyVerifyForTiming docstring.
		if cerr := s.dummyVerifyForTiming(ctx, in.Password); cerr != nil {
			return nil, cerr
		}
		return nil, ErrInvalidCredentials
	}

	user, err := s.users.GetUserByEmail(ctx, s.pool, email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			if cerr := s.dummyVerifyForTiming(ctx, in.Password); cerr != nil {
				return nil, cerr
			}
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("lookup user: %w", err)
	}

	if user.PasswordHash == nil {
		// Password-less account (OAuth-only). Don't reveal that — just
		// fail with the generic error and burn cycles on the dummy
		// hash. Same ctx-propagation rule as above.
		if cerr := s.dummyVerifyForTiming(ctx, in.Password); cerr != nil {
			return nil, cerr
		}
		return nil, ErrInvalidCredentials
	}
	ok, err := s.verifyPassword(ctx, in.Password, *user.PasswordHash)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		return nil, ErrInvalidCredentials
	}
	if !ok {
		return nil, ErrInvalidCredentials
	}

	token, hash, err := auth.GenerateSessionToken()
	if err != nil {
		return nil, fmt.Errorf("generate session token: %w", err)
	}
	expiresAt := time.Now().UTC().Add(s.cfg.Auth.SessionTTL)

	// Wrap the session insert and the teams lookup in one transaction
	// so a failure on the second leg doesn't leave an orphan session
	// row behind. Pre-fix, ListTeamsForUser returning an error after
	// CreateSession had already committed would surface as 500 to the
	// caller AND leak a session that would only get cleaned up by the
	// expires_at sweep (or the user logging in again, which would
	// just create yet another orphan).
	var teams []repository.UserTeam
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.sessions.CreateSession(ctx, tx, user.ID, hash, expiresAt); err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		t, err := s.teams.ListTeamsForUser(ctx, tx, user.ID)
		if err != nil {
			return fmt.Errorf("list teams: %w", err)
		}
		teams = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &LoginResult{
		User:             user,
		Teams:            teams,
		SessionToken:     token,
		SessionExpiresAt: expiresAt,
	}, nil
}

// LookupSession resolves a session cookie value to its row. It also loads
// the owning user, since handlers need both.
func (s *AuthService) LookupSession(ctx context.Context, rawToken string) (repository.Session, repository.User, error) {
	if rawToken == "" {
		return repository.Session{}, repository.User{}, ErrSessionNotFound
	}
	hash := auth.HashSessionToken(rawToken)
	sess, err := s.sessions.GetSessionByTokenHash(ctx, s.pool, hash)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return repository.Session{}, repository.User{}, ErrSessionNotFound
		}
		return repository.Session{}, repository.User{}, fmt.Errorf("lookup session: %w", err)
	}
	user, err := s.users.GetUserByID(ctx, s.pool, sess.UserID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return repository.Session{}, repository.User{}, ErrSessionNotFound
		}
		return repository.Session{}, repository.User{}, fmt.Errorf("load user: %w", err)
	}
	return sess, user, nil
}

// Logout revokes the session by id. It is intentionally idempotent — a
// repeated logout against an already-revoked session is not an error,
// but the distinction is emitted in the logs so a steady stream of
// "no-op" logouts (which can indicate session-fixation probes or a
// buggy client clicking logout twice) shows up in telemetry.
func (s *AuthService) Logout(ctx context.Context, sessionID uuid.UUID) error {
	revoked, err := s.sessions.RevokeSession(ctx, s.pool, sessionID, time.Now().UTC())
	if err != nil {
		return err
	}
	if revoked {
		s.logger.InfoContext(ctx, "session revoked",
			slog.String("session_id", sessionID.String()))
	} else {
		s.logger.InfoContext(ctx, "session logout no-op (already revoked or missing)",
			slog.String("session_id", sessionID.String()))
	}
	return nil
}

// IssueCSRF returns a CSRF token bound to the given session id.
func (s *AuthService) IssueCSRF(sessionID uuid.UUID) string {
	return s.csrf.Issue(sessionID)
}

// VerifyCSRF reports whether the token is valid for the session.
func (s *AuthService) VerifyCSRF(sessionID uuid.UUID, token string) bool {
	return s.csrf.Verify(sessionID, token)
}

// HashParams returns the active argon2id parameters. Exposed so tests can
// build matching hashes without re-deriving from config.
func (s *AuthService) HashParams() auth.HashParams { return s.hashParams }

func normalizeEmail(in string) (string, error) {
	trimmed := strings.TrimSpace(in)
	if trimmed == "" {
		return "", errors.New("empty email")
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil {
		return "", err
	}
	return strings.ToLower(addr.Address), nil
}
