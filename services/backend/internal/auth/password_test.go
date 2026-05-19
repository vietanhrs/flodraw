package auth_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
)

// fastParams keep unit tests under ~10ms each by using small argon2 params.
// Production uses auth.DefaultHashParams.
var fastParams = auth.HashParams{
	MemoryKiB:   1024,
	Iterations:  1,
	Parallelism: 1,
	SaltLen:     16,
	KeyLen:      32,
}

func TestHashPassword_RoundTrip(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	must := require.New(t)

	encoded, err := auth.HashPassword("correct horse battery staple", fastParams)
	must.NoError(err)
	is.True(strings.HasPrefix(encoded, "$argon2id$v=19$"))

	ok, err := auth.VerifyPassword("correct horse battery staple", encoded)
	must.NoError(err)
	is.True(ok)
}

func TestVerifyPassword_WrongPasswordFails(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	must := require.New(t)

	encoded, err := auth.HashPassword("right", fastParams)
	must.NoError(err)

	ok, err := auth.VerifyPassword("wrong", encoded)
	must.NoError(err)
	is.False(ok)
}

func TestHashPassword_DifferentSaltsProduceDifferentHashes(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	must := require.New(t)

	a, err := auth.HashPassword("same", fastParams)
	must.NoError(err)
	b, err := auth.HashPassword("same", fastParams)
	must.NoError(err)
	is.NotEqual(a, b, "salt must randomize the output for the same plaintext")
}

func TestVerifyPassword_MalformedHash(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	cases := []string{
		"",
		"not-a-hash",
		"$argon2i$v=19$m=1024,t=1,p=1$YWJj$YWJj", // wrong algorithm
		"$argon2id$v=99$m=1024,t=1,p=1$YWJj$YWJj",     // wrong version
		"$argon2id$v=19$m=bad,t=1,p=1$YWJj$YWJj",      // unparseable params
		"$argon2id$v=19$m=1024,t=1,p=1$!notb64!$YWJj", // bad salt encoding
	}
	for _, c := range cases {
		ok, err := auth.VerifyPassword("any", c)
		is.ErrorIs(err, auth.ErrInvalidPasswordHash, "input: %q", c)
		is.False(ok)
	}
}

func TestVerifyPassword_DummyHashRejectsAnything(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	must := require.New(t)

	// DummyHash is used to keep login response time uniform when an email
	// lookup misses. It must be parseable but must not match any real input.
	ok, err := auth.VerifyPassword("any input", auth.DummyHash)
	must.NoError(err, "dummy hash must parse")
	is.False(ok)
}

func TestHashPassword_RejectsZeroParams(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	_, err := auth.HashPassword("p", auth.HashParams{})
	is.Error(err)
}
