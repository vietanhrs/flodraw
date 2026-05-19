// Package config owns environment and configuration parsing for the backend.
//
// Precedence (high to low): CLI flag > env var (FLODRAW_*) > config file > defaults.
// Viper is configured by the cmd package; this package only knows how to
// unmarshal the resolved values into a strongly-typed Config.
package config

import (
	"fmt"
	"time"

	"github.com/spf13/viper"
)

// Config is the strongly-typed view of resolved configuration values.
type Config struct {
	Log      LogConfig      `mapstructure:"log"`
	HTTP     HTTPConfig     `mapstructure:"http"`
	Database DatabaseConfig `mapstructure:"database"`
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

// DatabaseConfig holds the PostgreSQL DSN. The pool is configured by the
// repository layer when it is added in action plan step 5.
type DatabaseConfig struct {
	DSN string `mapstructure:"dsn"`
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
	return nil
}
