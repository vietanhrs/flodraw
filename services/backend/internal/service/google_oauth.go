package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

const googleProvider = "google"

// GoogleProfile is the verified identity returned by Google.
type GoogleProfile struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	Picture       string
}

// GoogleOAuthProvider abstracts Google's endpoints so tests can exercise the
// auth flow without external HTTP calls.
type GoogleOAuthProvider interface {
	AuthCodeURL(state string) string
	Exchange(ctx context.Context, code string) (*GoogleProfile, error)
}

// DefaultGoogleOAuthProvider implements the OAuth code flow against Google's
// token endpoint and validates the returned id_token through tokeninfo.
type DefaultGoogleOAuthProvider struct {
	cfg    config.GoogleOAuthConfig
	client *http.Client
}

// NewDefaultGoogleOAuthProvider builds a Google provider for production use.
func NewDefaultGoogleOAuthProvider(cfg config.GoogleOAuthConfig) *DefaultGoogleOAuthProvider {
	return &DefaultGoogleOAuthProvider{
		cfg:    cfg,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

// AuthCodeURL returns the Google consent URL for the opaque server-side state.
func (p *DefaultGoogleOAuthProvider) AuthCodeURL(state string) string {
	q := url.Values{}
	q.Set("client_id", p.cfg.ClientID)
	q.Set("redirect_uri", p.cfg.RedirectURL)
	q.Set("response_type", "code")
	q.Set("scope", "openid email profile")
	q.Set("state", state)
	q.Set("access_type", "online")
	return "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode()
}

// Exchange trades an auth code for tokens and verifies the id_token.
func (p *DefaultGoogleOAuthProvider) Exchange(ctx context.Context, code string) (*GoogleProfile, error) {
	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", p.cfg.ClientID)
	form.Set("client_secret", p.cfg.ClientSecret)
	form.Set("redirect_uri", p.cfg.RedirectURL)
	form.Set("grant_type", "authorization_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("exchange google code: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read google token response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("google token exchange failed: status %d", resp.StatusCode)
	}
	var token struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &token); err != nil {
		return nil, fmt.Errorf("decode google token response: %w", err)
	}
	if token.IDToken == "" {
		return nil, errors.New("google token response missing id_token")
	}
	return p.verifyIDToken(ctx, token.IDToken)
}

func (p *DefaultGoogleOAuthProvider) verifyIDToken(ctx context.Context, idToken string) (*GoogleProfile, error) {
	q := url.Values{}
	q.Set("id_token", idToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://oauth2.googleapis.com/tokeninfo?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("verify google id token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("google id token verification failed: status %d", resp.StatusCode)
	}
	var out struct {
		Audience      string `json:"aud"`
		Subject       string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified any    `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode google tokeninfo: %w", err)
	}
	if out.Audience != p.cfg.ClientID {
		return nil, ErrInvalidOAuthState
	}
	verified := false
	switch v := out.EmailVerified.(type) {
	case bool:
		verified = v
	case string:
		verified = strings.EqualFold(v, "true")
	}
	return &GoogleProfile{
		Subject: out.Subject, Email: out.Email, EmailVerified: verified,
		Name: out.Name, Picture: out.Picture,
	}, nil
}

// OAuthStartResult is the redirect target for /auth/google/start.
type OAuthStartResult struct {
	RedirectURL string
}

// OAuthCallbackResult is the successful login state for the callback handler.
type OAuthCallbackResult struct {
	LoginResult
	ReturnURL string
}

// OAuthRedirectError carries the validated return URL for callback failures
// that should be surfaced back in the browser app.
type OAuthRedirectError struct {
	ReturnURL string
	Err       error
}

func (e *OAuthRedirectError) Error() string { return e.Err.Error() }
func (e *OAuthRedirectError) Unwrap() error { return e.Err }

// StartGoogleOAuth creates a server-side state row and returns Google's
// authorization URL.
func (s *AuthService) StartGoogleOAuth(ctx context.Context, returnTo string, inviteToken *string) (*OAuthStartResult, error) {
	if s.googleOAuth == nil || !s.cfg.Auth.Google.Enabled() {
		return nil, ErrOAuthNotConfigured
	}
	returnURL, err := s.validateOAuthReturnURL(returnTo)
	if err != nil {
		return nil, err
	}
	state, stateHash, err := auth.GenerateSessionToken()
	if err != nil {
		return nil, fmt.Errorf("generate oauth state: %w", err)
	}
	var inviteHash *string
	if inviteToken != nil && strings.TrimSpace(*inviteToken) != "" {
		h := auth.HashSessionToken(*inviteToken)
		inviteHash = &h
	}
	_, err = s.oauthStates.CreateState(ctx, s.pool, repository.OAuthState{
		Provider: googleProvider, StateHash: stateHash, ReturnURL: returnURL,
		InviteTokenHash: inviteHash, ExpiresAt: time.Now().UTC().Add(s.cfg.Auth.Google.StateTTL),
	})
	if err != nil {
		return nil, fmt.Errorf("create oauth state: %w", err)
	}
	return &OAuthStartResult{RedirectURL: s.googleOAuth.AuthCodeURL(state)}, nil
}

// CompleteGoogleOAuth consumes state, verifies Google identity, creates or
// links the local account, creates a session, and optionally accepts an invite.
func (s *AuthService) CompleteGoogleOAuth(ctx context.Context, state, code string) (*OAuthCallbackResult, error) {
	if s.googleOAuth == nil || !s.cfg.Auth.Google.Enabled() {
		return nil, ErrOAuthNotConfigured
	}
	if strings.TrimSpace(state) == "" || strings.TrimSpace(code) == "" {
		return nil, ErrInvalidOAuthState
	}
	stateHash := auth.HashSessionToken(state)
	now := time.Now().UTC()
	oauthState, err := s.oauthStates.ConsumeState(ctx, s.pool, googleProvider, stateHash, now)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrInvalidOAuthState
		}
		return nil, fmt.Errorf("consume oauth state: %w", err)
	}
	profile, err := s.googleOAuth.Exchange(ctx, code)
	if err != nil {
		return nil, &OAuthRedirectError{ReturnURL: oauthState.ReturnURL, Err: fmt.Errorf("google oauth exchange: %w", err)}
	}
	if profile == nil || strings.TrimSpace(profile.Subject) == "" || !profile.EmailVerified {
		return nil, &OAuthRedirectError{ReturnURL: oauthState.ReturnURL, Err: ErrGoogleEmailNotVerified}
	}
	email, err := normalizeEmail(profile.Email)
	if err != nil {
		return nil, &OAuthRedirectError{ReturnURL: oauthState.ReturnURL, Err: ErrInvalidInput}
	}
	displayName := strings.TrimSpace(profile.Name)
	if displayName == "" {
		displayName = strings.Split(email, "@")[0]
	}
	var avatarURL *string
	if strings.TrimSpace(profile.Picture) != "" {
		avatar := strings.TrimSpace(profile.Picture)
		avatarURL = &avatar
	}

	result := &OAuthCallbackResult{ReturnURL: oauthState.ReturnURL}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		user, err := s.resolveGoogleUser(ctx, tx, profile.Subject, email, displayName, avatarURL, now)
		if err != nil {
			return err
		}
		if oauthState.InviteTokenHash != nil {
			lookup := s.inviteLookupOrNil()
			if lookup == nil {
				return ErrInviteTokenExpired
			}
			if _, err := lookup.AcceptInviteByHash(ctx, tx, *oauthState.InviteTokenHash, user.ID, now); err != nil {
				return err
			}
		}
		sessionToken, sessionHash, err := auth.GenerateSessionToken()
		if err != nil {
			return fmt.Errorf("generate session token: %w", err)
		}
		expiresAt := now.Add(s.cfg.Auth.SessionTTL)
		if _, err := s.sessions.CreateSession(ctx, tx, user.ID, sessionHash, expiresAt); err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		teams, err := s.teams.ListTeamsForUser(ctx, tx, user.ID)
		if err != nil {
			return fmt.Errorf("list teams: %w", err)
		}
		result.LoginResult = LoginResult{User: user, Teams: teams, SessionToken: sessionToken, SessionExpiresAt: expiresAt}
		return nil
	})
	if err != nil {
		return nil, &OAuthRedirectError{ReturnURL: oauthState.ReturnURL, Err: err}
	}
	return result, nil
}

// CancelGoogleOAuth consumes state after the provider redirects back with an
// OAuth error so the browser can return to the originating app.
func (s *AuthService) CancelGoogleOAuth(ctx context.Context, state string) (string, error) {
	if s.googleOAuth == nil || !s.cfg.Auth.Google.Enabled() {
		return "", ErrOAuthNotConfigured
	}
	if strings.TrimSpace(state) == "" {
		return "", ErrInvalidOAuthState
	}
	oauthState, err := s.oauthStates.ConsumeState(ctx, s.pool, googleProvider, auth.HashSessionToken(state), time.Now().UTC())
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", ErrInvalidOAuthState
		}
		return "", fmt.Errorf("consume oauth state: %w", err)
	}
	return oauthState.ReturnURL, nil
}

func (s *AuthService) resolveGoogleUser(ctx context.Context, tx pgx.Tx, subject, email, displayName string, avatarURL *string, now time.Time) (repository.User, error) {
	if ident, err := s.identities.GetByProviderSubject(ctx, tx, googleProvider, subject); err == nil {
		user, err := s.users.GetUserByID(ctx, tx, ident.UserID)
		if err != nil {
			return repository.User{}, err
		}
		_ = s.users.MarkEmailVerified(ctx, tx, user.ID, now)
		if err := s.users.UpdateOAuthProfile(ctx, tx, user.ID, displayName, avatarURL); err != nil {
			return repository.User{}, err
		}
		return s.users.GetUserByID(ctx, tx, user.ID)
	} else if !errors.Is(err, repository.ErrNotFound) {
		return repository.User{}, err
	}

	user, created, err := s.users.GetOrCreateOAuthUser(ctx, tx, repository.User{
		Email: email, DisplayName: displayName, AvatarURL: avatarURL, EmailVerifiedAt: &now,
	})
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return repository.User{}, err
		}
		// A concurrent INSERT ... ON CONFLICT DO NOTHING can observe the
		// unique conflict but not see the just-committed row in that same
		// statement snapshot. A follow-up statement in this transaction
		// can now reload it and continue the identity link.
		user, err = s.users.GetUserByEmail(ctx, tx, email)
		if err != nil {
			return repository.User{}, err
		}
		created = false
	}
	if created {
		team, err := s.teams.CreateTeam(ctx, tx, s.cfg.Auth.PersonalTeamName, user.ID, user.ID)
		if err != nil {
			return repository.User{}, err
		}
		if err := s.teams.AddMember(ctx, tx, team.ID, user.ID, "owner"); err != nil {
			return repository.User{}, err
		}
	} else {
		_ = s.users.MarkEmailVerified(ctx, tx, user.ID, now)
		if err := s.users.UpdateOAuthProfile(ctx, tx, user.ID, displayName, avatarURL); err != nil {
			return repository.User{}, err
		}
	}
	linkedUserID, err := s.identities.LinkIdentity(ctx, tx, user.ID, googleProvider, subject, email)
	if err != nil {
		return repository.User{}, err
	}
	return s.users.GetUserByID(ctx, tx, linkedUserID)
}

func (s *AuthService) validateOAuthReturnURL(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		raw = strings.TrimRight(firstConfiguredOrigin(s.cfg), "/") + "/pages"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", ErrInvalidInput
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", ErrInvalidInput
	}
	allowed := allowedReturnOrigins(s.cfg)
	for _, origin := range allowed {
		if strings.EqualFold(origin, u.Scheme+"://"+u.Host) {
			return u.String(), nil
		}
	}
	return "", ErrInvalidInput
}

func allowedReturnOrigins(cfg *config.Config) []string {
	raw := cfg.Auth.Google.AllowedReturnOrigins
	if strings.TrimSpace(raw) == "" {
		raw = cfg.HTTP.PublicOrigin
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimRight(strings.TrimSpace(part), "/")
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func firstConfiguredOrigin(cfg *config.Config) string {
	origins := allowedReturnOrigins(cfg)
	if len(origins) > 0 {
		return origins[0]
	}
	return "http://localhost:5173"
}
