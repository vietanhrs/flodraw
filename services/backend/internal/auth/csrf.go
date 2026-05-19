package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"

	"github.com/google/uuid"
)

// CSRFHeaderName is the request header read on session-authenticated
// mutating endpoints.
const CSRFHeaderName = "X-CSRF-Token"

// ErrCSRFInvalid is returned when a CSRF token fails validation.
var ErrCSRFInvalid = errors.New("invalid csrf token")

// CSRF issues and validates stateless CSRF tokens.
//
// A CSRF token is base64url(HMAC-SHA256(secret, session_id)). The session ID
// is the persistent UUID of the row in sessions. Because the secret is
// server-side, an attacker cannot forge tokens for a stolen session, and
// rotating the secret invalidates all outstanding CSRF tokens at once.
type CSRF struct {
	secret []byte
}

// NewCSRF builds a CSRF token issuer. The secret must be at least 32 bytes;
// validation lives in config.
func NewCSRF(secret string) *CSRF {
	return &CSRF{secret: []byte(secret)}
}

// Issue returns a CSRF token bound to the given session ID.
func (c *CSRF) Issue(sessionID uuid.UUID) string {
	mac := hmac.New(sha256.New, c.secret)
	id := sessionID
	mac.Write(id[:])
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Verify checks token against the expected HMAC for sessionID. It compares
// in constant time via hmac.Equal.
func (c *CSRF) Verify(sessionID uuid.UUID, token string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return false
	}
	expected := hmac.New(sha256.New, c.secret)
	id := sessionID
	expected.Write(id[:])
	return hmac.Equal(decoded, expected.Sum(nil))
}
