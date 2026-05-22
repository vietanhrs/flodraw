package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
)

// CSRFHeaderName is the request header read on session-authenticated
// mutating endpoints.
const CSRFHeaderName = "X-CSRF-Token"

// ErrCSRFInvalid is returned when a CSRF token fails validation.
var ErrCSRFInvalid = errors.New("invalid csrf token")

// csrfTimestampBytes is the size of the issuance timestamp field
// embedded in every CSRF token. 8 bytes = uint64 unix-seconds, big
// endian. Wide enough to never roll over.
const csrfTimestampBytes = 8

// csrfTokenBytes is the total length of a decoded CSRF token:
// timestamp || HMAC-SHA256(secret, session_id || timestamp).
const csrfTokenBytes = csrfTimestampBytes + sha256.Size

// CSRF issues and validates stateless CSRF tokens.
//
// A CSRF token is base64url(timestamp || HMAC-SHA256(secret,
// session_id || timestamp)) where timestamp is 8 bytes of unix-seconds
// big-endian. The HMAC is computed over BOTH the session id and the
// timestamp so an attacker can't replace the timestamp bytes without
// invalidating the MAC.
//
// Issued tokens are valid for the configured TTL. Expired or
// future-dated tokens are rejected, so a leaked token is bounded in
// blast radius even if the session itself remains active. Rotating
// the server secret invalidates every outstanding token at once.
//
// Now() is a clock seam for tests; production passes time.Now.
type CSRF struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewCSRF builds a CSRF token issuer. The secret must be at least 32
// bytes (validation lives in config). ttl bounds how long an issued
// token remains valid; a non-positive ttl disables the expiry check
// (used by some tests).
func NewCSRF(secret string, ttl time.Duration) *CSRF {
	return &CSRF{
		secret: []byte(secret),
		ttl:    ttl,
		now:    time.Now,
	}
}

// Issue returns a CSRF token bound to the given session ID and stamped
// with the current time.
func (c *CSRF) Issue(sessionID uuid.UUID) string {
	return c.issueAt(sessionID, c.now())
}

func (c *CSRF) issueAt(sessionID uuid.UUID, at time.Time) string {
	// Clamp to [0, math.MaxInt64] before the uint64 conversion so
	// gosec G115 is satisfied structurally rather than by suppression.
	// Pre-epoch tokens (sec < 0) collapse to 0, which Verify will
	// either treat as "too old" (under any positive TTL) or accept as
	// the epoch when expiry is disabled — both are fine for a token
	// type meant to be issued from time.Now().
	sec := at.Unix()
	var unsigned uint64
	if sec > 0 {
		unsigned = uint64(sec)
	}
	var ts [csrfTimestampBytes]byte
	binary.BigEndian.PutUint64(ts[:], unsigned)

	mac := hmac.New(sha256.New, c.secret)
	id := sessionID
	mac.Write(id[:])
	mac.Write(ts[:])
	sum := mac.Sum(nil)

	out := make([]byte, 0, csrfTokenBytes)
	out = append(out, ts[:]...)
	out = append(out, sum...)
	return base64.RawURLEncoding.EncodeToString(out)
}

// Verify checks token against the expected HMAC for sessionID and
// rejects tokens older than the configured TTL or stamped in the
// future. Compares the MAC in constant time via hmac.Equal.
func (c *CSRF) Verify(sessionID uuid.UUID, token string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != csrfTokenBytes {
		return false
	}
	ts := decoded[:csrfTimestampBytes]
	receivedMac := decoded[csrfTimestampBytes:]

	expected := hmac.New(sha256.New, c.secret)
	id := sessionID
	expected.Write(id[:])
	expected.Write(ts)
	if !hmac.Equal(receivedMac, expected.Sum(nil)) {
		return false
	}

	if c.ttl > 0 {
		// Clamp before the int64 conversion so gosec G115 is happy
		// structurally. A token whose unsigned timestamp exceeds
		// math.MaxInt64 would be in the year ~292 billion AD — no
		// real token ever lands here, and clamping to math.MaxInt64
		// makes any such garbage token verify as far-future and get
		// rejected by the leeway check below.
		raw := binary.BigEndian.Uint64(ts)
		var secs int64
		if raw > math.MaxInt64 {
			secs = math.MaxInt64
		} else {
			secs = int64(raw)
		}
		issued := time.Unix(secs, 0)
		now := c.now()
		// Reject future-dated tokens with a small leeway for clock
		// skew between issue and verify (e.g. issue on one node,
		// verify on another).
		const futureLeeway = 5 * time.Second
		if issued.After(now.Add(futureLeeway)) {
			return false
		}
		if now.Sub(issued) > c.ttl {
			return false
		}
	}
	return true
}
