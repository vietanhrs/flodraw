// Package auth owns auth/session primitives: argon2id password hashing,
// session token generation and hashing, and HMAC-based CSRF tokens.
//
// Higher-level flows (signup, login, logout, /me, email verification) live in
// internal/service. Repository access lives in internal/repository.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// HashParams configures argon2id. Defaults follow OWASP guidance (2023).
type HashParams struct {
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
	SaltLen     uint32
	KeyLen      uint32
}

// DefaultHashParams targets ~64 MiB memory and ~50ms wall time on commodity
// hardware. Override for tests by setting all four fields to small values.
var DefaultHashParams = HashParams{
	MemoryKiB:   64 * 1024,
	Iterations:  3,
	Parallelism: 4,
	SaltLen:     16,
	KeyLen:      32,
}

// ErrInvalidPasswordHash is returned by VerifyPassword when the stored hash
// is not in the expected PHC format.
var ErrInvalidPasswordHash = errors.New("invalid password hash format")

// HashPassword produces a PHC-formatted argon2id hash:
//
//	$argon2id$v=19$m=<m>,t=<t>,p=<p>$<base64-salt>$<base64-hash>
//
// Salts are read from crypto/rand. The returned string is safe to store in
// the database and survives parameter rotation because the params live
// inside the hash.
func HashPassword(password string, p HashParams) (string, error) {
	if p.SaltLen == 0 || p.KeyLen == 0 || p.Iterations == 0 || p.MemoryKiB == 0 || p.Parallelism == 0 {
		return "", fmt.Errorf("hash params have zero field: %+v", p)
	}
	salt := make([]byte, p.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("read salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, p.Iterations, p.MemoryKiB, p.Parallelism, p.KeyLen)
	encoded := fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		p.MemoryKiB, p.Iterations, p.Parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
	return encoded, nil
}

// VerifyPassword compares password against the stored PHC-encoded hash in
// constant time. It returns (true, nil) on match, (false, nil) on mismatch,
// and (false, ErrInvalidPasswordHash) on a malformed encoded string.
func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	// Expected: "", "argon2id", "v=19", "m=...,t=...,p=...", "<salt>", "<hash>"
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, ErrInvalidPasswordHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, ErrInvalidPasswordHash
	}
	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false, ErrInvalidPasswordHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, ErrInvalidPasswordHash
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, ErrInvalidPasswordHash
	}
	keyLen := len(expected)
	if keyLen <= 0 || keyLen > 1<<20 {
		return false, ErrInvalidPasswordHash
	}
	actual := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(keyLen))
	return subtle.ConstantTimeCompare(expected, actual) == 1, nil
}

// DummyHash is a precomputed argon2id hash used to keep login response time
// uniform when an email lookup fails. Without this, attackers can enumerate
// registered emails by timing the response.
//
// The plaintext is irrelevant — it just needs to be a real, parseable hash so
// VerifyPassword does the same work as on a registered user.
const DummyHash = "$argon2id$v=19$m=65536,t=3,p=4$" +
	"AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
