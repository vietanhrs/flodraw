package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/vietanhrs/flodraw/services/backend/internal/config"
)

// SessionTokenBytes is the entropy of a session token (32 bytes ≈ 256 bits).
const SessionTokenBytes = 32

// GenerateSessionToken returns a fresh session token (the value that goes in
// the client cookie) and its SHA-256 hex digest (the value stored in the
// sessions table). Tokens come from crypto/rand, never math/rand.
func GenerateSessionToken() (token, hash string, err error) {
	raw := make([]byte, SessionTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("read session token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	hash = HashSessionToken(token)
	return token, hash, nil
}

// HashSessionToken hashes a raw session token for DB lookup. SHA-256 is
// sufficient because the input has full entropy already; we are not
// protecting against brute force, just preventing trivial impersonation
// from a DB read.
func HashSessionToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// SetSessionCookie writes the session cookie with the configured attributes.
// expiresAt is used for Expires/Max-Age so the browser drops the cookie when
// the server-side session expires.
//
// Secure is configurable (test harnesses use http://) so gosec's G124 cannot
// statically prove it's true. Production config sets it true; CookieConfig
// validation lives in package config.
//
//nolint:gosec // G124: Secure is config-driven; validated in package config.
func SetSessionCookie(w http.ResponseWriter, cfg config.CookieConfig, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     cfg.Name,
		Value:    token,
		Path:     cfg.Path,
		Domain:   cfg.Domain,
		Expires:  expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		Secure:   cfg.Secure,
		HttpOnly: true,
		SameSite: cfg.SameSiteMode(),
	})
}

// ClearSessionCookie expires the session cookie on the client.
//
//nolint:gosec // G124: Secure is config-driven; validated in package config.
func ClearSessionCookie(w http.ResponseWriter, cfg config.CookieConfig) {
	http.SetCookie(w, &http.Cookie{
		Name:     cfg.Name,
		Value:    "",
		Path:     cfg.Path,
		Domain:   cfg.Domain,
		MaxAge:   -1,
		Secure:   cfg.Secure,
		HttpOnly: true,
		SameSite: cfg.SameSiteMode(),
	})
}
