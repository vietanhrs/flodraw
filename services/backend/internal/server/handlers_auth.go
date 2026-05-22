package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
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

// Per-endpoint body size caps. Defense-in-depth on top of the
// connection-level read timeout: the encoding/json decoder happily
// processes deeply nested JSON until its recursion exhausts the
// goroutine stack, so capping the body keeps the worst-case nesting
// bounded too.
//
// Sizes chosen by what each endpoint actually needs:
//   - bodyCapSmall:    auth credentials, invite/verification tokens,
//     slug-only requests. None of these legitimately
//     need more than a kilobyte; we leave 16 KiB of
//     headroom for non-malicious clients.
//   - bodyCapMedium:   bookkeeping payloads — folder renames, page
//     creation without inline pageData, etc.
//   - bodyCapLarge:    page-data writes. The wire `pageData` blob is
//     the only thing that genuinely needs the old
//     1 MiB cap; everything else got there because
//     decodeJSON's default was 1 MiB.
const (
	bodyCapSmall  int64 = 16 * 1024
	bodyCapMedium int64 = 64 * 1024
	bodyCapLarge  int64 = 1 << 20
)

// ErrBodyTooLarge is returned by decodeJSONLimited when the request
// body exceeds the per-endpoint cap. HTTP layer maps this to 413 so
// the client can distinguish "your payload is huge" from generic
// "your JSON is broken".
var ErrBodyTooLarge = errors.New("request body exceeds size limit")

// decodeJSONLimited enforces the per-endpoint body cap, decodes one
// JSON value into into, and rejects anything trailing the value (a
// second JSON value, extra non-whitespace bytes, etc.).
//
// The previous implementation wrapped r.Body in io.LimitReader, which
// is a "stop reading after N bytes" wrapper. The decoder only reads
// enough to parse one value, so a request like `{}` plus megabytes of
// trailing whitespace went through without ever tripping the cap —
// trailing bytes were happily drained by net/http when the handler
// returned. http.MaxBytesReader is the correct primitive: reads past
// the cap return *http.MaxBytesError, surfaced here as ErrBodyTooLarge.
//
// dec.Token() after Decode is the canonical "single JSON value" check:
// it consumes trailing whitespace and returns io.EOF when nothing
// remains, or the next token if the body carries extra content.
func decodeJSONLimited(r *http.Request, into any, max int64) error {
	r.Body = http.MaxBytesReader(nil, r.Body, max)
	defer func() { _ = r.Body.Close() }()

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return ErrBodyTooLarge
		}
		return err
	}
	if _, err := dec.Token(); err == nil {
		// Token returned a real token → body had more than one value.
		return errors.New("body must contain a single JSON value")
	} else if !errors.Is(err, io.EOF) {
		// Could be *http.MaxBytesError if the trailing data pushed
		// total reads past the cap.
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return ErrBodyTooLarge
		}
		return err
	}
	return nil
}

// decodeJSON is the small-cap default for endpoints that don't carry
// user-generated payloads. New handlers should prefer decodeJSONLimited
// with an explicit cap when they take pageData / templates / etc.
func decodeJSON(r *http.Request, into any) error {
	return decodeJSONLimited(r, into, bodyCapSmall)
}

// writeDecodeError maps decodeJSONLimited's errors to the right HTTP
// response: 413 for ErrBodyTooLarge, 400 invalid_input for anything
// else (malformed JSON, unknown fields, trailing content).
func writeDecodeError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrBodyTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body exceeds size limit")
		return
	}
	writeError(w, http.StatusBadRequest, "invalid_input", "malformed JSON")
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
		writeDecodeError(w, err)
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
	if err := s.emailVerificationService.SendSignupVerification(r.Context(), result.User, result.VerificationToken); err != nil {
		s.logger.WarnContext(r.Context(), "signup verification email delivery failed",
			slog.String("user_id", result.User.ID.String()),
			slog.Any("error", err))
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
		writeDecodeError(w, err)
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
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if req.Token == "" {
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
