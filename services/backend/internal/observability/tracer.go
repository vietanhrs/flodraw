package observability

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// TracerName is the instrumentation library name used when creating spans.
// Stable across the codebase so backends can filter by it.
const TracerName = "github.com/vietanhrs/flodraw/services/backend"

// SetupTracer installs a process-wide OpenTelemetry tracer provider and
// the W3C tracecontext + baggage propagators as the global defaults.
//
// No span exporter is configured: spans are created (so trace/span IDs flow
// through context and can be logged) but nothing leaves the process. When an
// OTLP/Jaeger exporter is wired later, only this function changes — call
// sites use otel.Tracer(TracerName).
//
// The returned shutdown func should be deferred from main so any future
// batch span processor flushes before exit. With the current no-exporter
// setup the shutdown is a no-op.
func SetupTracer(ctx context.Context, serviceName, version string) (shutdown func(context.Context) error, err error) {
	res, err := resource.New(ctx,
		resource.WithAttributes(
			attribute.String("service.name", serviceName),
			attribute.String("service.version", version),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("build otel resource: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return tp.Shutdown, nil
}
