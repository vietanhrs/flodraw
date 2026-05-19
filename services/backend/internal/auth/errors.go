package auth

import "errors"

// ErrUnauthorized is returned when a request lacks a valid session.
var ErrUnauthorized = errors.New("unauthorized")

// ErrEmailNotVerified is returned when a user attempts an action gated on
// having a verified email address (e.g., inviting collaborators).
var ErrEmailNotVerified = errors.New("email not verified")
