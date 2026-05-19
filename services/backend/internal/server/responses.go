package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

// errorBody is the OpenAPI Error schema.
type errorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Code: code, Message: message})
}

// writeServiceError maps a service-layer error to the canonical HTTP
// response. Unknown errors are logged at error level and returned as
// internal_error so callers never see DB internals.
func writeServiceError(w http.ResponseWriter, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "request payload failed validation")
	case errors.Is(err, service.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "email or password is incorrect")
	case errors.Is(err, service.ErrEmailInUse):
		writeError(w, http.StatusConflict, "email_in_use", "an account with this email already exists")
	case errors.Is(err, service.ErrSessionNotFound):
		writeError(w, http.StatusUnauthorized, "unauthorized", "session expired or missing")
	case errors.Is(err, service.ErrVerificationTokenInvalid):
		writeError(w, http.StatusGone, "verification_token_invalid", "verification token is invalid")
	case errors.Is(err, service.ErrVerificationTokenExpired):
		writeError(w, http.StatusGone, "verification_token_expired", "verification token has expired")
	case errors.Is(err, service.ErrVerificationTokenConsumed):
		writeError(w, http.StatusGone, "verification_token_consumed", "verification token already used")
	default:
		logger.Error("unhandled service error", slog.Any("error", err))
		writeError(w, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
	}
}

// ----- OpenAPI response bodies -----

type userBody struct {
	ID              uuid.UUID  `json:"id"`
	Email           string     `json:"email"`
	DisplayName     string     `json:"displayName"`
	AvatarURL       *string    `json:"avatarUrl"`
	IsEmailVerified bool       `json:"isEmailVerified"`
	EmailVerifiedAt *time.Time `json:"emailVerifiedAt"`
}

type teamBody struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	OwnerUserID uuid.UUID `json:"ownerUserId"`
	Role        string    `json:"role"`
}

type authResponse struct {
	User  userBody   `json:"user"`
	Teams []teamBody `json:"teams"`
}

type meResponse struct {
	authResponse
	IsAdmin bool `json:"isAdmin"`
}

type csrfResponse struct {
	Token string `json:"token"`
}

func toUserBody(u repository.User) userBody {
	return userBody{
		ID:              u.ID,
		Email:           u.Email,
		DisplayName:     u.DisplayName,
		AvatarURL:       u.AvatarURL,
		IsEmailVerified: u.EmailVerifiedAt != nil,
		EmailVerifiedAt: u.EmailVerifiedAt,
	}
}

func toTeamBodies(teams []repository.UserTeam) []teamBody {
	out := make([]teamBody, 0, len(teams))
	for _, t := range teams {
		out = append(out, teamBody{ID: t.ID, Name: t.Name, OwnerUserID: t.OwnerUserID, Role: t.Role})
	}
	return out
}
