package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

type signupRequest struct {
	Email       string  `json:"email"`
	Password    string  `json:"password"`
	DisplayName string  `json:"displayName"`
	InviteToken *string `json:"inviteToken,omitempty"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type confirmVerificationRequest struct {
	Token string `json:"token"`
}

func decodeJSON(r *http.Request, into any) error {
	defer func() { _ = r.Body.Close() }()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20)) // 1 MiB cap
	dec.DisallowUnknownFields()
	return dec.Decode(into)
}

func (s *Server) handleGoogleStart(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	var inviteToken *string
	if raw := query.Get("inviteToken"); raw != "" {
		inviteToken = &raw
	}
	result, err := s.authService.StartGoogleOAuth(r.Context(), query.Get("returnTo"), inviteToken)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	// #nosec G710 -- RedirectURL is produced by the configured Google OAuth provider.
	http.Redirect(w, r, result.RedirectURL, http.StatusFound)
}

func (s *Server) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	if oauthErr := r.URL.Query().Get("error"); oauthErr != "" {
		returnURL, err := s.authService.CancelGoogleOAuth(r.Context(), r.URL.Query().Get("state"))
		if err != nil {
			writeServiceError(w, r, err)
			return
		}
		if redirectURL := oauthCodeRedirectURL(returnURL, "oauth_denied"); redirectURL != "" {
			// #nosec G710 -- returnURL was validated before the consumed OAuth state was stored.
			http.Redirect(w, r, redirectURL, http.StatusFound)
			return
		}
		writeError(w, http.StatusBadRequest, "oauth_denied", oauthErr)
		return
	}
	result, err := s.authService.CompleteGoogleOAuth(r.Context(), r.URL.Query().Get("state"), r.URL.Query().Get("code"))
	if err != nil {
		if redirectURL := oauthErrorRedirectURL(r, err); redirectURL != "" {
			http.Redirect(w, r, redirectURL, http.StatusFound)
			return
		}
		writeServiceError(w, r, err)
		return
	}
	auth.SetSessionCookie(w, s.cfg.Auth.Cookie, result.SessionToken, result.SessionExpiresAt)
	// #nosec G710 -- ReturnURL was validated against auth.google.allowed-return-origins before state creation.
	http.Redirect(w, r, result.ReturnURL, http.StatusFound)
}

func oauthErrorRedirectURL(_ *http.Request, err error) string {
	var redirectErr *service.OAuthRedirectError
	if !errors.As(err, &redirectErr) || redirectErr.ReturnURL == "" {
		return ""
	}
	code := ""
	switch {
	case errors.Is(err, service.ErrInviteTokenExpired):
		code = "invite_token_expired"
	case errors.Is(err, service.ErrInviteNotPending):
		code = "invite_not_pending"
	case errors.Is(err, service.ErrInviteEmailMismatch):
		code = "invite_email_mismatch"
	case errors.Is(err, service.ErrGoogleEmailNotVerified):
		code = "email_not_verified"
	case errors.Is(err, service.ErrInvalidOAuthState):
		code = "oauth_state_invalid"
	}
	if code == "" {
		return ""
	}
	u, parseErr := url.Parse(redirectErr.ReturnURL)
	if parseErr != nil {
		return ""
	}
	q := u.Query()
	q.Set("error", code)
	u.RawQuery = q.Encode()
	return u.String()
}

func oauthCodeRedirectURL(returnURL, code string) string {
	u, parseErr := url.Parse(returnURL)
	if parseErr != nil {
		return ""
	}
	q := u.Query()
	q.Set("error", code)
	u.RawQuery = q.Encode()
	return u.String()
}

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) {
	var req signupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "malformed JSON")
		return
	}
	result, err := s.authService.Signup(r.Context(), service.SignupInput{
		Email:       req.Email,
		Password:    req.Password,
		DisplayName: req.DisplayName,
		InviteToken: req.InviteToken,
	})
	if err != nil {
		// Per design L179 and OpenAPI, invite-claim failures during
		// email/password signup must surface as 400 with the same
		// stable codes the accept/decline endpoints use at 410/409.
		// Intercept here so the global mapper (which serves the
		// invite-action contract) is not used.
		switch {
		case errors.Is(err, service.ErrInviteTokenExpired):
			writeError(w, http.StatusBadRequest, "invite_token_expired", "invite token has expired")
		case errors.Is(err, service.ErrInviteNotPending):
			writeError(w, http.StatusBadRequest, "invite_not_pending", "invite is not pending")
		case errors.Is(err, service.ErrInviteEmailMismatch):
			writeError(w, http.StatusBadRequest, "invite_email_mismatch", "invite email does not match signup email")
		default:
			writeServiceError(w, r, err)
		}
		return
	}
	auth.SetSessionCookie(w, s.cfg.Auth.Cookie, result.SessionToken, result.SessionExpiresAt)
	writeJSON(w, http.StatusCreated, authResponse{
		User:  toUserBody(result.User),
		Teams: toTeamBodies(result.Teams),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "malformed JSON")
		return
	}
	result, err := s.authService.Login(r.Context(), service.LoginInput{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	auth.SetSessionCookie(w, s.cfg.Auth.Cookie, result.SessionToken, result.SessionExpiresAt)
	writeJSON(w, http.StatusOK, authResponse{
		User:  toUserBody(result.User),
		Teams: toTeamBodies(result.Teams),
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFromContext(r.Context()) // requireSession ran upstream
	if err := s.authService.Logout(r.Context(), sess.ID); err != nil {
		writeServiceError(w, r, err)
		return
	}
	auth.ClearSessionCookie(w, s.cfg.Auth.Cookie)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCSRF(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFromContext(r.Context())
	writeJSON(w, http.StatusOK, csrfResponse{Token: s.authService.IssueCSRF(sess.ID)})
}

func (s *Server) handleSendEmailVerification(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	if _, err := s.emailVerificationService.Send(r.Context(), user.ID); err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) handleConfirmEmailVerification(w http.ResponseWriter, r *http.Request) {
	var req confirmVerificationRequest
	if err := decodeJSON(r, &req); err != nil || req.Token == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "token is required")
		return
	}
	if err := s.emailVerificationService.Confirm(r.Context(), req.Token); err != nil {
		// writeServiceError maps all three stable codes
		// (verification_token_invalid / _consumed / _expired) to 410.
		writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
