// Package config owns environment and configuration parsing for the backend.
//
// Precedence (high to low): CLI flag > env var (FLODRAW_*) > config file > defaults.
// Viper is configured by the cmd package; this package only knows how to
// unmarshal the resolved values into a strongly-typed Config.
package config

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config is the strongly-typed view of resolved configuration values.
type Config struct {
	Log      LogConfig      `mapstructure:"log"`
	HTTP     HTTPConfig     `mapstructure:"http"`
	Database DatabaseConfig `mapstructure:"database"`
	Auth     AuthConfig     `mapstructure:"auth"`
	Email    EmailConfig    `mapstructure:"email"`
}

// LogConfig controls log level and output format.
type LogConfig struct {
	Level  string `mapstructure:"level"`
	Format string `mapstructure:"format"`
}

// HTTPConfig configures the public HTTP listener and shutdown behavior.
type HTTPConfig struct {
	Addr            string        `mapstructure:"addr"`
	PublicOrigin    string        `mapstructure:"public-origin"`
	ReadTimeout     time.Duration `mapstructure:"read-timeout"`
	WriteTimeout    time.Duration `mapstructure:"write-timeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown-timeout"`
}

// DatabaseConfig holds connection settings for the PostgreSQL pool.
type DatabaseConfig struct {
	DSN             string        `mapstructure:"dsn"`
	MaxConns        int32         `mapstructure:"max-conns"`
	MinConns        int32         `mapstructure:"min-conns"`
	MaxConnLifetime time.Duration `mapstructure:"max-conn-lifetime"`
	MaxConnIdleTime time.Duration `mapstructure:"max-conn-idle-time"`
	HealthCheckPing time.Duration `mapstructure:"health-check-ping"`
}

// EmailConfig controls transactional email delivery. When SMTPHost is empty,
// the backend logs verification links instead of sending real email so local
// development can still complete the flow.
type EmailConfig struct {
	From            string        `mapstructure:"from"`
	SMTPHost        string        `mapstructure:"smtp-host"`
	SMTPPort        int           `mapstructure:"smtp-port"`
	SMTPUsername    string        `mapstructure:"smtp-username"`
	SMTPPassword    string        `mapstructure:"smtp-password"`
	VerificationURL string        `mapstructure:"verification-url"`
	SendTimeout     time.Duration `mapstructure:"send-timeout"`
	QueueSize       int           `mapstructure:"queue-size"`
}

// SMTPEnabled reports whether transactional email should be sent via SMTP.
func (c EmailConfig) SMTPEnabled() bool {
	return strings.TrimSpace(c.SMTPHost) != ""
}

// AuthConfig holds auth/session policy: cookie attributes, session TTL, and
// the CSRF signing secret. The CSRF secret is required at startup; sessions
// will not function without it.
type AuthConfig struct {
	CSRFSecret       string             `mapstructure:"csrf-secret"`
	CSRFTokenTTL     time.Duration      `mapstructure:"csrf-token-ttl"`
	SessionTTL       time.Duration      `mapstructure:"session-ttl"`
	VerificationTTL  time.Duration      `mapstructure:"verification-ttl"`
	InviteTTL        time.Duration      `mapstructure:"invite-ttl"`
	PasswordMinLen   int                `mapstructure:"password-min-len"`
	Cookie           CookieConfig       `mapstructure:"cookie"`
	Google           GoogleOAuthConfig  `mapstructure:"google"`
	PersonalTeamName string             `mapstructure:"personal-team-name"`
	Argon2           Argon2Config       `mapstructure:"argon2"`
	RateLimit        RateLimitConfig    `mapstructure:"rate-limit"`
	TrustedProxies   TrustedProxyConfig `mapstructure:"trusted-proxies"`
}

// GoogleOAuthConfig configures the Google OAuth code flow. ClientID,
// ClientSecret, and RedirectURL must be set together to enable the routes.
type GoogleOAuthConfig struct {
	ClientID             string        `mapstructure:"client-id"`
	ClientSecret         string        `mapstructure:"client-secret"`
	RedirectURL          string        `mapstructure:"redirect-url"`
	AllowedReturnOrigins string        `mapstructure:"allowed-return-origins"`
	StateTTL             time.Duration `mapstructure:"state-ttl"`
}

// Enabled reports whether Google OAuth has enough config to run.
func (c GoogleOAuthConfig) Enabled() bool {
	return strings.TrimSpace(c.ClientID) != "" &&
		strings.TrimSpace(c.ClientSecret) != "" &&
		strings.TrimSpace(c.RedirectURL) != ""
}

// RateLimitConfig caps how often a single client IP can hit the auth
// endpoints. Burst is the bucket capacity; PerMinute is the steady-state
// refill rate. Two separate buckets so the cheap CSRF-protected
// verification path can have a tighter cap than the expensive
// argon2-running login/signup path.
//
// LoginPerMinute applies to /v1/auth/login, /v1/auth/signup, the
// Google OAuth start/callback pair, and /v1/auth/email/verification/confirm
// (all DB-touching or argon2-running). VerificationPerMinute applies to
// /v1/auth/email/verification (mailer-spam).
//
// 0 in any field disables that limiter (useful in tests).
type RateLimitConfig struct {
	LoginPerMinute        int `mapstructure:"login-per-minute"`
	LoginBurst            int `mapstructure:"login-burst"`
	VerificationPerMinute int `mapstructure:"verification-per-minute"`
	VerificationBurst     int `mapstructure:"verification-burst"`
}

// TrustedProxyConfig controls which X-Forwarded-For / X-Real-IP headers
// the rate limiter and the request-IP middleware honor. If Enabled is
// false (the default), the client IP is always derived from
// net.RemoteAddr — never from a forwarded header. This is the safe
// default because an attacker can otherwise spoof an arbitrary IP via
// X-Forwarded-For and trivially defeat the per-IP rate limit.
//
// When the backend is behind a trusted reverse proxy (nginx, an L7 load
// balancer, etc.), set Enabled=true so the leftmost untrusted entry in
// X-Forwarded-For is honored.
type TrustedProxyConfig struct {
	Enabled bool `mapstructure:"enabled"`
}

// CookieConfig configures the session cookie. SameSite accepts "lax",
// "strict", or "none". For cross-site deployments use "none" with Secure=true.
//
// AllowInsecure must be explicitly set to true to permit Secure=false (HTTP-
// only deployments). Without it, a misconfigured production deploy that
// sets FLODRAW_AUTH_COOKIE_SECURE=false would silently ship session
// cookies over HTTP. config.validate fails startup in that case.
type CookieConfig struct {
	Name          string `mapstructure:"name"`
	Domain        string `mapstructure:"domain"`
	Path          string `mapstructure:"path"`
	Secure        bool   `mapstructure:"secure"`
	SameSite      string `mapstructure:"same-site"`
	AllowInsecure bool   `mapstructure:"allow-insecure"`
}

// Argon2Config exposes argon2id parameters so they can be tuned per
// environment. Defaults follow OWASP guidance (2023).
//
// HashConcurrency bounds how many argon2id Hash/Verify calls can run at
// once across the process. Each call allocates MemoryKiB and spins up
// Parallelism worker threads, so unbounded concurrency under a login
// flood would either OOM the process or thrash all CPU cores. A small
// cap (default 4) makes excess requests queue on a semaphore — they
// block on Acquire bounded by request ctx, so callers still see a clean
// ctx-deadline error if the queue grows past the request timeout.
type Argon2Config struct {
	MemoryKiB       uint32 `mapstructure:"memory-kib"`
	Iterations      uint32 `mapstructure:"iterations"`
	Parallelism     uint8  `mapstructure:"parallelism"`
	SaltLen         uint32 `mapstructure:"salt-len"`
	KeyLen          uint32 `mapstructure:"key-len"`
	HashConcurrency int    `mapstructure:"hash-concurrency"`
}

// SameSiteMode returns the parsed http.SameSite value for the cookie config.
func (c CookieConfig) SameSiteMode() http.SameSite {
	switch strings.ToLower(c.SameSite) {
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}

// Load resolves configuration from viper into a Config and validates it.
func Load() (*Config, error) {
	setDefaults()

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func setDefaults() {
	viper.SetDefault("log.level", "info")
	viper.SetDefault("log.format", "json")

	viper.SetDefault("http.addr", ":8080")
	viper.SetDefault("http.public-origin", "http://localhost:5173")
	viper.SetDefault("http.read-timeout", 15*time.Second)
	viper.SetDefault("http.write-timeout", 30*time.Second)
	viper.SetDefault("http.shutdown-timeout", 30*time.Second)

	viper.SetDefault("database.max-conns", 25)
	viper.SetDefault("database.min-conns", 2)
	viper.SetDefault("database.max-conn-lifetime", 1*time.Hour)
	viper.SetDefault("database.max-conn-idle-time", 30*time.Minute)
	viper.SetDefault("database.health-check-ping", 1*time.Minute)

	viper.SetDefault("email.from", "")
	viper.SetDefault("email.smtp-host", "")
	viper.SetDefault("email.smtp-port", 587)
	viper.SetDefault("email.smtp-username", "")
	viper.SetDefault("email.smtp-password", "")
	viper.SetDefault("email.verification-url", "")
	viper.SetDefault("email.send-timeout", 10*time.Second)
	viper.SetDefault("email.queue-size", 100)

	viper.SetDefault("auth.session-ttl", 30*24*time.Hour)
	viper.SetDefault("auth.csrf-token-ttl", 24*time.Hour)
	viper.SetDefault("auth.verification-ttl", 24*time.Hour)
	viper.SetDefault("auth.invite-ttl", 7*24*time.Hour)
	viper.SetDefault("auth.password-min-len", 8)
	viper.SetDefault("auth.google.client-id", "")
	viper.SetDefault("auth.google.client-secret", "")
	viper.SetDefault("auth.google.redirect-url", "")
	viper.SetDefault("auth.google.allowed-return-origins", "")
	viper.SetDefault("auth.google.state-ttl", 10*time.Minute)
	viper.SetDefault("auth.personal-team-name", "Personal")
	viper.SetDefault("auth.cookie.name", "flodraw_session")
	viper.SetDefault("auth.cookie.path", "/")
	viper.SetDefault("auth.cookie.secure", true)
	viper.SetDefault("auth.cookie.same-site", "lax")
	viper.SetDefault("auth.cookie.allow-insecure", false)
	// Rate limits per-IP. Login is expensive (argon2id ≈ 50ms each);
	// 10/min keeps a brute-force attacker bounded while not affecting
	// real users. Email verification is cheap but spammable.
	viper.SetDefault("auth.rate-limit.login-per-minute", 10)
	viper.SetDefault("auth.rate-limit.login-burst", 5)
	viper.SetDefault("auth.rate-limit.verification-per-minute", 5)
	viper.SetDefault("auth.rate-limit.verification-burst", 3)
	viper.SetDefault("auth.trusted-proxies.enabled", false)
	viper.SetDefault("auth.argon2.memory-kib", uint32(64*1024))
	viper.SetDefault("auth.argon2.iterations", uint32(3))
	viper.SetDefault("auth.argon2.parallelism", uint8(4))
	viper.SetDefault("auth.argon2.salt-len", uint32(16))
	viper.SetDefault("auth.argon2.key-len", uint32(32))
	// 4 concurrent hashes ≈ 256 MiB resident at the default 64 MiB
	// MemoryKiB — safe on a 1 GiB-memory pod. Tune up on bigger boxes.
	viper.SetDefault("auth.argon2.hash-concurrency", 4)
}

func (c *Config) validate() error {
	switch c.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("invalid log.level %q (allowed: debug, info, warn, error)", c.Log.Level)
	}
	switch c.Log.Format {
	case "json", "text":
	default:
		return fmt.Errorf("invalid log.format %q (allowed: json, text)", c.Log.Format)
	}
	if c.HTTP.Addr == "" {
		return fmt.Errorf("http.addr is required")
	}
	if strings.TrimSpace(c.HTTP.PublicOrigin) == "" {
		// Required by the WebSocket Origin allowlist: an empty value
		// would make originPatterns return nil, which fail-closes for
		// browsers (good) but fail-opens for non-browser clients (bad).
		return fmt.Errorf("http.public-origin is required")
	}
	if c.Database.DSN == "" {
		return fmt.Errorf("database.dsn is required")
	}
	if c.Email.SMTPPort <= 0 || c.Email.SMTPPort > 65535 {
		return fmt.Errorf("email.smtp-port must be a valid TCP port")
	}
	if c.Email.SendTimeout <= 0 {
		return fmt.Errorf("email.send-timeout must be positive")
	}
	if c.Email.QueueSize < 1 {
		return fmt.Errorf("email.queue-size must be >= 1")
	}
	if c.Email.SMTPEnabled() && strings.TrimSpace(c.Email.From) == "" {
		return fmt.Errorf("email.from is required when email.smtp-host is set")
	}
	if len(c.Auth.CSRFSecret) < 32 {
		return fmt.Errorf("auth.csrf-secret must be at least 32 bytes")
	}
	if c.Auth.SessionTTL <= 0 {
		return fmt.Errorf("auth.session-ttl must be positive")
	}
	if c.Auth.VerificationTTL <= 0 {
		return fmt.Errorf("auth.verification-ttl must be positive")
	}
	if c.Auth.InviteTTL <= 0 {
		return fmt.Errorf("auth.invite-ttl must be positive")
	}
	if c.Auth.PasswordMinLen < 8 {
		return fmt.Errorf("auth.password-min-len must be at least 8")
	}
	googleConfigured := strings.TrimSpace(c.Auth.Google.ClientID) != "" ||
		strings.TrimSpace(c.Auth.Google.ClientSecret) != "" ||
		strings.TrimSpace(c.Auth.Google.RedirectURL) != ""
	if googleConfigured && !c.Auth.Google.Enabled() {
		return fmt.Errorf("auth.google.client-id, client-secret, and redirect-url must be set together")
	}
	if c.Auth.Google.StateTTL <= 0 {
		return fmt.Errorf("auth.google.state-ttl must be positive")
	}
	if c.Auth.Argon2.HashConcurrency < 1 {
		return fmt.Errorf("auth.argon2.hash-concurrency must be >= 1")
	}
	if c.Auth.CSRFTokenTTL <= 0 {
		return fmt.Errorf("auth.csrf-token-ttl must be positive")
	}
	sameSite := strings.ToLower(c.Auth.Cookie.SameSite)
	switch sameSite {
	case "lax", "strict", "none":
	default:
		return fmt.Errorf("invalid auth.cookie.same-site %q (allowed: lax, strict, none)", c.Auth.Cookie.SameSite)
	}
	// Refuse to ship session cookies over HTTP unless the operator
	// explicitly opts in. Without this, an env-var typo
	// (FLODRAW_AUTH_COOKIE_SECURE=false) silently downgrades the entire
	// session security model.
	if !c.Auth.Cookie.Secure && !c.Auth.Cookie.AllowInsecure {
		return fmt.Errorf("auth.cookie.secure is false but auth.cookie.allow-insecure is not set; refusing to ship session cookies over HTTP")
	}
	// SameSite=None requires Secure=true; browsers reject the combo
	// otherwise. Fail loudly at startup instead of silently breaking
	// every cross-site request.
	if sameSite == "none" && !c.Auth.Cookie.Secure {
		return fmt.Errorf("auth.cookie.same-site=none requires auth.cookie.secure=true (browsers reject the combo)")
	}
	if c.Auth.RateLimit.LoginPerMinute < 0 || c.Auth.RateLimit.LoginBurst < 0 {
		return fmt.Errorf("auth.rate-limit.login-* must be >= 0")
	}
	if c.Auth.RateLimit.VerificationPerMinute < 0 || c.Auth.RateLimit.VerificationBurst < 0 {
		return fmt.Errorf("auth.rate-limit.verification-* must be >= 0")
	}
	return nil
}
