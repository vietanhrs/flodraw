package auth_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
)

const testSecret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" // 32 bytes for tests only

func TestCSRF_VerifyAcceptsIssuedToken(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	must := require.New(t)

	c := auth.NewCSRF(testSecret)
	sessID := uuid.New()

	token := c.Issue(sessID)
	must.NotEmpty(token)

	is.True(c.Verify(sessID, token))
}

func TestCSRF_VerifyRejectsDifferentSession(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	c := auth.NewCSRF(testSecret)
	a, b := uuid.New(), uuid.New()
	token := c.Issue(a)
	is.False(c.Verify(b, token), "token issued for session A must not validate for session B")
}

func TestCSRF_VerifyRejectsDifferentSecret(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	a := auth.NewCSRF(testSecret)
	other := "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	b := auth.NewCSRF(other)

	sessID := uuid.New()
	token := a.Issue(sessID)
	is.False(b.Verify(sessID, token), "token signed by secret A must not validate under secret B")
}

func TestCSRF_VerifyRejectsTamperedToken(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	c := auth.NewCSRF(testSecret)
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

	c := auth.NewCSRF(testSecret)
	sessID := uuid.New()

	for _, s := range []string{"", "!", "not-base64-!@#$", "AAAA"} {
		is.False(c.Verify(sessID, s), "input: %q", s)
	}
}
