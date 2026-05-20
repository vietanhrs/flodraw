package service

import "errors"

// ErrInviteNotFound is returned when an invite id or token does not match
// any row. Maps to 404 with code "not_found".
var ErrInviteNotFound = errors.New("invite not found")

// ErrInviteTokenExpired is returned when the invite's expires_at has passed.
// HTTP layer maps to 410 with stable code "invite_token_expired" per
// OpenAPI for /v1/invites/{accept,decline}.
var ErrInviteTokenExpired = errors.New("invite token expired")

// ErrInviteNotPending is returned when an invite was already accepted,
// declined, or cancelled. HTTP layer maps to 409 with stable code
// "invite_not_pending".
var ErrInviteNotPending = errors.New("invite not pending")

// ErrInviteEmailMismatch is returned by /v1/invites/accept when the
// authenticated user's verified email does not match the invite email.
// HTTP layer maps to 400 with stable code "invite_email_mismatch".
var ErrInviteEmailMismatch = errors.New("invite email mismatch")

// ErrEmailNotVerified is returned when an action requires a verified email
// (inviting collaborators, accepting an invite) and the caller has not
// verified theirs. HTTP layer maps to 403 with code "email_not_verified".
var ErrEmailNotVerified = errors.New("email not verified")

// ErrCannotModifyOwner is returned when the caller tries to update or
// remove the team owner via the member endpoints. The owner row is
// protected by a DB trigger; this gives the HTTP layer a 400.
var ErrCannotModifyOwner = errors.New("cannot modify the team owner")
