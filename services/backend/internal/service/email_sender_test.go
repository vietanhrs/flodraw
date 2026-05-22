package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/config"
)

func TestVerificationURLUsesConfiguredBase(t *testing.T) {
	cfg := &config.Config{}
	cfg.Email.VerificationURL = "https://app.example.com/auth/email/verify?returnTo=%2Fpages"

	got, err := verificationURL(cfg, "raw-token")
	require.NoError(t, err)
	require.Equal(t, "https://app.example.com/auth/email/verify?returnTo=%2Fpages&token=raw-token", got)
}

func TestVerificationURLFallsBackToPublicOrigin(t *testing.T) {
	cfg := &config.Config{}
	cfg.HTTP.PublicOrigin = "http://localhost:5173/"

	got, err := verificationURL(cfg, "raw-token")
	require.NoError(t, err)
	require.Equal(t, "http://localhost:5173/auth/email/verify?token=raw-token", got)
}
