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

	var base slog.Handler
	switch strings.ToLower(cfg.Log.Format) {
	case "text":
		base = slog.NewTextHandler(os.Stderr, opts)
	default:
		base = slog.NewJSONHandler(os.Stderr, opts)
	}

	// Wrap in a ContextHandler so every *slog.Logger in the process —
	// including the per-service loggers injected at startup — surfaces
	// request-scoped attrs (request_id, trace_id, user_id, …) attached
	// to ctx by the HTTP middleware. Without this wrap, calls like
	// s.logger.InfoContext(ctx, …) would silently drop those attrs
	// because the stock JSON/text handlers ignore the ctx argument.
	handler := NewContextHandler(base)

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
