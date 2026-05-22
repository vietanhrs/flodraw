// Package service owns business use cases: signup, login, logout, email
// verification, and /v1/me. Handlers in internal/server are thin: parse
// input, call a service method, render the response.
//
// Service-level errors live here so handlers can map them to HTTP responses
// without depending on repository internals.
package service

import "errors"

// ErrInvalidCredentials is returned by Login when the email or password is
// wrong. The same error is returned for both cases to prevent email
// enumeration.
var ErrInvalidCredentials = errors.New("invalid credentials")

// ErrEmailInUse is returned by Signup when the email already has an account.
var ErrEmailInUse = errors.New("email in use")

// ErrInvalidInput is returned for malformed request payloads that pass JSON
// decoding but fail field validation (short password, missing display name,
// invalid email shape).
var ErrInvalidInput = errors.New("invalid input")

// ErrSessionNotFound is returned by session-loading code when the cookie
// references a session that does not exist, is revoked, or is expired.
var ErrSessionNotFound = errors.New("session not found")

// ErrOAuthNotConfigured is returned when an OAuth route is hit before the
// provider credentials are configured.
var ErrOAuthNotConfigured = errors.New("oauth not configured")

// ErrInvalidOAuthState is returned for missing, expired, consumed, or
// otherwise invalid OAuth callback state.
var ErrInvalidOAuthState = errors.New("invalid oauth state")

// ErrGoogleEmailNotVerified is returned when Google does not assert a verified
// email address for the authenticated identity.
var ErrGoogleEmailNotVerified = errors.New("google email not verified")

// ErrVerificationTokenInvalid is returned by ConfirmEmailVerification when
// the token is unknown.
var ErrVerificationTokenInvalid = errors.New("verification token invalid")

// ErrVerificationTokenExpired is returned by ConfirmEmailVerification when
// the token has passed its expires_at.
var ErrVerificationTokenExpired = errors.New("verification token expired")

// ErrVerificationTokenConsumed is returned by ConfirmEmailVerification when
// the token has already been used.
var ErrVerificationTokenConsumed = errors.New("verification token consumed")
