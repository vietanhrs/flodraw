// Package observability owns structured logging, tracing, and runtime metrics.
//
// Logger: log/slog with a JSON or text handler chosen by config.
// Tracer: OpenTelemetry no-op provider until an exporter is wired.
package observability

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/vietanhrs/flodraw/services/backend/internal/config"
)

// NewLogger builds the process-wide slog.Logger from config and installs it
// as slog.Default so libraries that log through the package-level API share
// the same handler.
func NewLogger(cfg *config.Config) (*slog.Logger, error) {
	level, err := parseLevel(cfg.Log.Level)
	if err != nil {
		return nil, err
	}

	opts := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	switch strings.ToLower(cfg.Log.Format) {
	case "text":
		handler = slog.NewTextHandler(os.Stderr, opts)
	default:
		handler = slog.NewJSONHandler(os.Stderr, opts)
	}

	logger := slog.New(handler).With(
		slog.String("service", "flodraw-backend"),
	)
	slog.SetDefault(logger)
	return logger, nil
}

func parseLevel(level string) (slog.Level, error) {
	switch strings.ToLower(level) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("unknown log level %q", level)
	}
}
