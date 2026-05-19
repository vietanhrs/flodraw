package auth_test

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
	"github.com/vietanhrs/flodraw/services/backend/internal/config"
)

func TestGenerateSessionToken_LengthAndUniqueness(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	must := require.New(t)

	seen := make(map[string]struct{}, 64)
	for i := 0; i < 64; i++ {
		token, hash, err := auth.GenerateSessionToken()
		must.NoError(err)

		raw, err := base64.RawURLEncoding.DecodeString(token)
		must.NoError(err)
		is.Len(raw, auth.SessionTokenBytes)
		is.Len(hash, 64) // sha256 hex = 64 chars

		_, dup := seen[token]
		is.False(dup, "tokens must be unique")
		seen[token] = struct{}{}
	}
}

func TestHashSessionToken_Deterministic(t *testing.T) {
	t.Parallel()
	is := assert.New(t)
	is.Equal(auth.HashSessionToken("abc"), auth.HashSessionToken("abc"))
	is.NotEqual(auth.HashSessionToken("abc"), auth.HashSessionToken("abd"))
}

func TestSetSessionCookie_HasSecureAttributes(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	cfg := config.CookieConfig{
		Name:     "flodraw_session",
		Path:     "/",
		Secure:   true,
		SameSite: "lax",
	}
	w := httptest.NewRecorder()
	auth.SetSessionCookie(w, cfg, "tok", time.Now().Add(time.Hour))

	resp := w.Result()
	defer func() { _ = resp.Body.Close() }()
	cookies := resp.Cookies()
	require.Len(t, cookies, 1)

	c := cookies[0]
	is.Equal("flodraw_session", c.Name)
	is.Equal("tok", c.Value)
	is.True(c.HttpOnly, "session cookie must be HttpOnly to defeat XSS theft")
	is.True(c.Secure, "session cookie must be Secure")
	is.Equal(http.SameSiteLaxMode, c.SameSite)
	is.Positive(c.MaxAge)
}

func TestClearSessionCookie_ExpiresImmediately(t *testing.T) {
	t.Parallel()
	is := assert.New(t)

	cfg := config.CookieConfig{Name: "flodraw_session", Path: "/", Secure: true, SameSite: "lax"}
	w := httptest.NewRecorder()
	auth.ClearSessionCookie(w, cfg)
	resp := w.Result()
	defer func() { _ = resp.Body.Close() }()
	cookies := resp.Cookies()
	require.Len(t, cookies, 1)
	is.Equal(-1, cookies[0].MaxAge)
	is.Empty(cookies[0].Value)
}
