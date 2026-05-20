package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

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
			writeServiceError(w, s.logger, err)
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
		writeServiceError(w, s.logger, err)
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
		writeServiceError(w, s.logger, err)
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
		writeServiceError(w, s.logger, err)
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
		writeServiceError(w, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
