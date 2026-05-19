// Package auth owns OAuth (Google), password hashing, opaque session cookies
// backed by the sessions table, CSRF token issuance, and HTTP middleware for
// authenticated and admin-only routes. Email verification tokens and invite
// claim handling live here as well.
//
// See docs/technical-design.md sections "Auth And Authorization" and the
// OpenAPI surface under /v1/auth for the contract this package implements.
package auth
