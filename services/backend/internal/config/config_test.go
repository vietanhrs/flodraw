package config

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
)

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
}
