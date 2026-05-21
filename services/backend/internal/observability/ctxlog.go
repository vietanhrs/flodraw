package observability

import (
	"context"
	"log/slog"
)

// loggerCtxKey is the unexported context key under which a request-scoped
// *slog.Logger is stored.
type loggerCtxKey struct{}

// WithLogger returns a derived context that carries logger. Use this when
// you have a logger pre-enriched with request-scoped attributes
// (request_id, trace_id, user_id, …) so downstream code can pull it out
// via LoggerFromContext.
func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	if logger == nil {
		return ctx
	}
	return context.WithValue(ctx, loggerCtxKey{}, logger)
}

// LoggerFromContext returns the logger attached to ctx via WithLogger, or
// slog.Default() if none is present. Always returns a non-nil logger so
// callers can chain .With(...) / .Info(...) without nil-checks.
func LoggerFromContext(ctx context.Context) *slog.Logger {
	if ctx != nil {
		if v, ok := ctx.Value(loggerCtxKey{}).(*slog.Logger); ok && v != nil {
			return v
		}
	}
	return slog.Default()
}

// AppendLoggerAttrs returns a context whose logger has the additional
// attributes folded in. The caller's existing logger (if any) is the
// parent; otherwise slog.Default() is used. Pass-through when no attrs.
func AppendLoggerAttrs(ctx context.Context, attrs ...slog.Attr) context.Context {
	if len(attrs) == 0 {
		return ctx
	}
	base := LoggerFromContext(ctx)
	args := make([]any, len(attrs))
	for i, a := range attrs {
		args[i] = a
	}
	return WithLogger(ctx, base.With(args...))
}
