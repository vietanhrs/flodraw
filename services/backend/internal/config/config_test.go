package config

import (
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

// TestLoadReadsGoogleOAuthEnv verifies the env-var binding path for the
// Google OAuth fields — added in #24, kept here so a future viper
// upgrade doesn't silently break the FLODRAW_AUTH_GOOGLE_* env reads.
func TestLoadReadsGoogleOAuthEnv(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	viper.SetEnvPrefix("FLODRAW")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	viper.AutomaticEnv()
	// These required keys are normally registered by serve command flags.
	viper.SetDefault("database.dsn", "")
	viper.SetDefault("auth.csrf-secret", "")

	t.Setenv("FLODRAW_DATABASE_DSN", "postgres://flodraw:flodraw@localhost:5432/flodraw?sslmode=disable")
	t.Setenv("FLODRAW_AUTH_CSRF_SECRET", "change-me-to-32-or-more-random-bytes")
	t.Setenv("FLODRAW_AUTH_GOOGLE_CLIENT_ID", "google-client-id")
	t.Setenv("FLODRAW_AUTH_GOOGLE_CLIENT_SECRET", "google-client-secret")
	t.Setenv("FLODRAW_AUTH_GOOGLE_REDIRECT_URL", "http://localhost:8080/v1/auth/google/callback")
	t.Setenv("FLODRAW_AUTH_GOOGLE_ALLOWED_RETURN_ORIGINS", "http://localhost:5173,http://localhost:5174")
	t.Setenv("FLODRAW_EMAIL_SMTP_HOST", "smtp.example.com")
	t.Setenv("FLODRAW_EMAIL_FROM", "no-reply@example.com")
	t.Setenv("FLODRAW_EMAIL_VERIFICATION_URL", "http://localhost:5173/auth/email/verify")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if !cfg.Auth.Google.Enabled() {
		t.Fatal("Google OAuth should be enabled from environment variables")
	}
	if got, want := cfg.Auth.Google.ClientID, "google-client-id"; got != want {
		t.Fatalf("ClientID = %q, want %q", got, want)
	}
	if got, want := cfg.Auth.Google.ClientSecret, "google-client-secret"; got != want {
		t.Fatalf("ClientSecret = %q, want %q", got, want)
	}
	if got, want := cfg.Auth.Google.RedirectURL, "http://localhost:8080/v1/auth/google/callback"; got != want {
		t.Fatalf("RedirectURL = %q, want %q", got, want)
	}
	if got, want := cfg.Auth.Google.AllowedReturnOrigins, "http://localhost:5173,http://localhost:5174"; got != want {
		t.Fatalf("AllowedReturnOrigins = %q, want %q", got, want)
	}
	if got, want := cfg.Email.SMTPHost, "smtp.example.com"; got != want {
		t.Fatalf("SMTPHost = %q, want %q", got, want)
	}
	if got, want := cfg.Email.From, "no-reply@example.com"; got != want {
		t.Fatalf("From = %q, want %q", got, want)
	}
	if got, want := cfg.Email.VerificationURL, "http://localhost:5173/auth/email/verify"; got != want {
		t.Fatalf("VerificationURL = %q, want %q", got, want)
	}
}

// validBaseConfig returns a Config that passes validate(). Tests mutate
// the field under test and re-validate to verify the rejection.
func validBaseConfig() *Config {
	cfg := &Config{}
	cfg.Log.Level = "info"
	cfg.Log.Format = "json"
	cfg.HTTP.Addr = ":8080"
	cfg.HTTP.PublicOrigin = "http://localhost:5173"
	cfg.Database.DSN = "postgres://localhost/x"
	cfg.Email.SMTPPort = 587
	cfg.Email.SendTimeout = 10 * time.Second
	cfg.Email.QueueSize = 100
	cfg.Auth.CSRFSecret = strings.Repeat("a", 32)
	cfg.Auth.CSRFTokenTTL = 24 * time.Hour
	cfg.Auth.SessionTTL = time.Hour
	cfg.Auth.VerificationTTL = time.Hour
	cfg.Auth.InviteTTL = time.Hour
	cfg.Auth.PasswordMinLen = 8
	cfg.Auth.Argon2.HashConcurrency = 4
	cfg.Auth.Cookie.SameSite = "lax"
	cfg.Auth.Cookie.Secure = true
	// Google OAuth validation requires StateTTL > 0 even when the
	// client credentials aren't set (the "disabled" state is
	// well-formed).
	cfg.Auth.Google.StateTTL = 10 * time.Minute
	return cfg
}

func TestValidate_BaseConfigIsAccepted(t *testing.T) {
	require.NoError(t, validBaseConfig().validate())
}

// TestValidate_RejectsInsecureCookieByDefault locks down the S2 guard:
// a misconfigured production deploy with Cookie.Secure=false should
// fail startup unless the operator explicitly set AllowInsecure.
func TestValidate_RejectsInsecureCookieByDefault(t *testing.T) {
	cfg := validBaseConfig()
	cfg.Auth.Cookie.Secure = false
	err := cfg.validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "secure")
}

func TestValidate_AcceptsInsecureCookieWhenAllowed(t *testing.T) {
	cfg := validBaseConfig()
	cfg.Auth.Cookie.Secure = false
	cfg.Auth.Cookie.AllowInsecure = true
	require.NoError(t, cfg.validate())
}

// TestValidate_RejectsSameSiteNoneWithoutSecure — browsers reject the
// combo, so we should fail loudly at startup.
func TestValidate_RejectsSameSiteNoneWithoutSecure(t *testing.T) {
	cfg := validBaseConfig()
	cfg.Auth.Cookie.SameSite = "none"
	cfg.Auth.Cookie.Secure = false
	cfg.Auth.Cookie.AllowInsecure = true // bypass the secure-required guard so we hit the none-requires-secure check
	err := cfg.validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "same-site=none")
}

func TestValidate_RejectsNegativeRateLimit(t *testing.T) {
	cfg := validBaseConfig()
	cfg.Auth.RateLimit.LoginPerMinute = -1
	require.Error(t, cfg.validate())
}

func TestValidate_RejectsNonPositiveCSRFTTL(t *testing.T) {
	cfg := validBaseConfig()
	cfg.Auth.CSRFTokenTTL = 0
	err := cfg.validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "csrf-token-ttl")
}
