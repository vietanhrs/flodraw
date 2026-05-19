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
		writeServiceError(w, s.logger, err)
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
		// Map a generic "not found" to the verification_token_invalid code so
		// callers see the OpenAPI-stated error codes for the 410 response.
		if errors.Is(err, service.ErrVerificationTokenInvalid) {
			writeError(w, http.StatusGone, "verification_token_invalid", "verification token is invalid")
			return
		}
		writeServiceError(w, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
