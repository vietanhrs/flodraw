package observability_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/observability"
)

// TestContextHandler_AttrsFromContextFlowIntoRecord guards the bug where
// a service-owned *slog.Logger built at startup dropped request_id /
// trace_id / user_id because the stock JSON handler ignores ctx. Wrapping
// it in ContextHandler must surface those attrs in the rendered record
// even though the logger itself was never .With(...)-enriched.
func TestContextHandler_AttrsFromContextFlowIntoRecord(t *testing.T) {
	var buf bytes.Buffer
	handler := observability.NewContextHandler(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	logger := slog.New(handler)

	ctx := observability.WithAttrs(context.Background(),
		slog.String("request_id", "req-abc"),
		slog.String("trace_id", "trace-123"),
	)
	logger.InfoContext(ctx, "service log line", slog.String("k", "v"))

	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	require.Equal(t, "service log line", got["msg"])
	require.Equal(t, "req-abc", got["request_id"])
	require.Equal(t, "trace-123", got["trace_id"])
	require.Equal(t, "v", got["k"])
}

// TestContextHandler_WithAttrsPreservesContextWrap verifies that a
// logger derived via .With(...) — slog's path that swaps the handler —
// still reads ctx attrs. Without preserving the wrap in WithAttrs,
// derived loggers would silently lose request scope.
func TestContextHandler_WithAttrsPreservesContextWrap(t *testing.T) {
	var buf bytes.Buffer
	handler := observability.NewContextHandler(slog.NewJSONHandler(&buf, nil))
	logger := slog.New(handler).With(slog.String("service", "x"))

	ctx := observability.WithAttrs(context.Background(),
		slog.String("user_id", "u-1"))
	logger.InfoContext(ctx, "derived")

	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	require.Equal(t, "x", got["service"])
	require.Equal(t, "u-1", got["user_id"])
}

// TestWithAttrs_AppendsToExisting verifies WithAttrs preserves attrs
// already attached to the parent context (typical middleware chain).
func TestWithAttrs_AppendsToExisting(t *testing.T) {
	ctx := observability.WithAttrs(context.Background(), slog.String("a", "1"))
	ctx = observability.WithAttrs(ctx, slog.String("b", "2"))

	attrs := observability.AttrsFromContext(ctx)
	require.Len(t, attrs, 2)
	require.Equal(t, "a", attrs[0].Key)
	require.Equal(t, "b", attrs[1].Key)
}

// TestWithAttrs_NoAttrsReturnsSameCtx checks the no-op fast path.
func TestWithAttrs_NoAttrsReturnsSameCtx(t *testing.T) {
	parent := context.Background()
	require.Equal(t, parent, observability.WithAttrs(parent))
}
