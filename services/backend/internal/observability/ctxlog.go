package observability

import (
	"context"
	"log/slog"
)

// ctxAttrsKey is the unexported context key under which request-scoped
// slog attributes are stored.
type ctxAttrsKey struct{}

// WithAttrs returns a derived context with the given attrs appended to
// any attrs already attached. ContextHandler (installed by NewLogger)
// reads these on every Handle call, so a logger that pre-existed the
// request — for example a *slog.Logger injected into a service at
// startup — still emits request_id / trace_id / user_id once that
// service calls logger.InfoContext(ctx, …). This is the only way to
// get the standard slog handlers to surface ctx-scoped attributes,
// since they ignore the ctx argument by themselves.
func WithAttrs(ctx context.Context, attrs ...slog.Attr) context.Context {
	if len(attrs) == 0 {
		return ctx
	}
	existing, _ := ctx.Value(ctxAttrsKey{}).([]slog.Attr)
	merged := make([]slog.Attr, 0, len(existing)+len(attrs))
	merged = append(merged, existing...)
	merged = append(merged, attrs...)
	return context.WithValue(ctx, ctxAttrsKey{}, merged)
}

// AttrsFromContext returns the attrs attached via WithAttrs, or nil. The
// returned slice is read-only; callers must not mutate it.
func AttrsFromContext(ctx context.Context) []slog.Attr {
	if ctx == nil {
		return nil
	}
	a, _ := ctx.Value(ctxAttrsKey{}).([]slog.Attr)
	return a
}

// ContextHandler is a slog.Handler that copies attrs attached to ctx via
// WithAttrs into every record before delegating to the inner handler.
// Wrap the production handler in NewLogger so every *slog.Logger in the
// process — including service-owned loggers built before the request
// arrived — picks up request-scoped attributes from ctx automatically.
type ContextHandler struct {
	inner slog.Handler
}

// NewContextHandler wraps inner so its Handle reads ctx attrs first.
func NewContextHandler(inner slog.Handler) *ContextHandler {
	return &ContextHandler{inner: inner}
}

// Enabled delegates to the inner handler.
func (h *ContextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

// Handle adds ctx-scoped attrs to r and delegates.
func (h *ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if attrs := AttrsFromContext(ctx); len(attrs) > 0 {
		r.AddAttrs(attrs...)
	}
	return h.inner.Handle(ctx, r)
}

// WithAttrs preserves the context-handler wrapping so .With(...) chains
// keep reading ctx attrs.
func (h *ContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ContextHandler{inner: h.inner.WithAttrs(attrs)}
}

// WithGroup preserves the context-handler wrapping.
func (h *ContextHandler) WithGroup(name string) slog.Handler {
	return &ContextHandler{inner: h.inner.WithGroup(name)}
}
