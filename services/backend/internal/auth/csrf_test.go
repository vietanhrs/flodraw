package auth_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
)

const (
	testSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" // 32 bytes for tests only
	testTTL    = 24 * time.Hour
)

func TestCSRF_VerifyAcceptsIssuedToken(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	must := require.New(t)

	c := auth.NewCSRF(testSecret, testTTL)
	sessID := uuid.New()

	token := c.Issue(sessID)
	must.NotEmpty(token)

	is.True(c.Verify(sessID, token))
}

func TestCSRF_VerifyRejectsDifferentSession(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	c := auth.NewCSRF(testSecret, testTTL)
	a, b := uuid.New(), uuid.New()
	token := c.Issue(a)
	is.False(c.Verify(b, token), "token issued for session A must not validate for session B")
}

func TestCSRF_VerifyRejectsDifferentSecret(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	a := auth.NewCSRF(testSecret, testTTL)
	other := "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	b := auth.NewCSRF(other, testTTL)

	sessID := uuid.New()
	token := a.Issue(sessID)
	is.False(b.Verify(sessID, token), "token signed by secret A must not validate under secret B")
}

func TestCSRF_VerifyRejectsTamperedToken(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	c := auth.NewCSRF(testSecret, testTTL)
	sessID := uuid.New()
	token := c.Issue(sessID)

	// Flip the first character so the decoded MAC bytes definitely change.
	// Avoid the last base64 char — under RawURLEncoding it may encode a
	// partial byte that round-trips identically after a single-bit flip.
	flipped := token[0] ^ 1
	if flipped == '+' || flipped == '/' || flipped == '=' { // keep RawURL alphabet
		flipped = token[0] ^ 2
	}
	tampered := string(flipped) + token[1:]
	is.False(c.Verify(sessID, tampered))
}

func TestCSRF_VerifyRejectsGarbage(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	c := auth.NewCSRF(testSecret, testTTL)
	sessID := uuid.New()

	for _, s := range []string{"", "!", "not-base64-!@#$", "AAAA"} {
		is.False(c.Verify(sessID, s), "input: %q", s)
	}
}

// TestCSRF_VerifyRejectsExpiredToken locks the S4 fix down: a token
// issued more than ttl ago must fail Verify even though the HMAC is
// otherwise valid. The token timestamp is stored as Unix seconds, so
// we need a TTL > 1s for the rounding to be safe; pick 1s and sleep
// 2s past it.
func TestCSRF_VerifyRejectsExpiredToken(t *testing.T) {
	t.Parallel()

	c := auth.NewCSRF(testSecret, time.Second)
	sessID := uuid.New()
	token := c.Issue(sessID)

	// Sanity: fresh token validates.
	require.True(t, c.Verify(sessID, token), "fresh token must validate")

	time.Sleep(2200 * time.Millisecond)
	require.False(t, c.Verify(sessID, token), "token past TTL must not validate")
}

// TestCSRF_VerifyZeroTTLDisablesExpiry keeps the test-friendly escape
// hatch alive: passing ttl <= 0 disables the expiry check so existing
// suites that don't care about time keep working.
func TestCSRF_VerifyZeroTTLDisablesExpiry(t *testing.T) {
	t.Parallel()

	c := auth.NewCSRF(testSecret, 0)
	sessID := uuid.New()
	token := c.Issue(sessID)
	time.Sleep(50 * time.Millisecond)
	require.True(t, c.Verify(sessID, token), "ttl<=0 must disable expiry check")
}
