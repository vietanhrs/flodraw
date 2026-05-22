// Package serve owns the HTTP server lifecycle: listener, recovery middleware,
// health and version routes, request logging, and graceful shutdown.
//
// The REST routes and WebSocket upgrade are mounted from the server package.
package serve

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/httputil"
	"github.com/vietanhrs/flodraw/services/backend/internal/observability"
	"github.com/vietanhrs/flodraw/services/backend/internal/server"
)

// BuildInfo carries -ldflags-injected build metadata into /version.
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

// Server runs the HTTP listener with recovery, request logging, health
// probes, and graceful shutdown. REST and WebSocket routes are mounted from
// the server package.
type Server struct {
	cfg     *config.Config
	logger  *slog.Logger
	api     *server.Server
	build   BuildInfo
	metrics *observability.Metrics
	pool    *pgxpool.Pool
}

// New constructs a Server with the resolved config, logger, REST API, build
// metadata for the /version endpoint, Prometheus metrics (mounted at
// /metrics), and the DB pool used by the /readyz probe.
func New(
	cfg *config.Config,
	logger *slog.Logger,
	api *server.Server,
	build BuildInfo,
	metrics *observability.Metrics,
	pool *pgxpool.Pool,
) *Server {
	return &Server{
		cfg:     cfg,
		logger:  logger,
		api:     api,
		build:   build,
		metrics: metrics,
		pool:    pool,
	}
}

// Run starts the listener and blocks until ctx is canceled, at which point it
// performs a graceful shutdown bounded by HTTP.ShutdownTimeout.
func (s *Server) Run(ctx context.Context) error {
	mux := chi.NewRouter()

	// Middleware order matters:
	//   RequestID  → seeds chi's request id (read by tracing + logger).
	//   tracing    → extracts/creates the OTel span before logging so the
	//                trace/span ids are available to the request logger.
	//   logger     → attaches request_id, trace_id, span_id to ctx via
	//                observability.WithAttrs. The ContextHandler wrapping
	//                every *slog.Logger reads them on each log call, so
	//                service-owned loggers that pre-existed the request
	//                still emit those attrs once they log with ctx.
	//   metrics    → counts requests and observes latencies once chi has
	//                routed (so the "route" label is the pattern, not the
	//                concrete path).
	//   CORS, recoverer round out the stack.
	mux.Use(middleware.RequestID)
	mux.Use(s.tracingMiddleware())
	mux.Use(s.loggerMiddleware())
	mux.Use(s.corsMiddleware())
	mux.Use(s.metricsMiddleware())
	mux.Use(s.requestLogger())
	mux.Use(s.recoverer())

	mux.Get("/healthz", s.handleHealthz)
	mux.Get("/readyz", s.handleReadyz)
	mux.Get("/version", s.handleVersion)
	if s.metrics != nil {
		mux.Handle("/metrics", s.metrics.Handler())
	}

	s.api.Mount(mux)

	httpSrv := &http.Server{
		Addr:         s.cfg.HTTP.Addr,
		Handler:      mux,
		ReadTimeout:  s.cfg.HTTP.ReadTimeout,
		WriteTimeout: s.cfg.HTTP.WriteTimeout,
		BaseContext:  func(_ net.Listener) context.Context { return ctx },
	}

	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("http server listening", slog.String("addr", s.cfg.HTTP.Addr))
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("http server: %w", err)
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		s.logger.Info("shutdown signal received")
	case err := <-errCh:
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.cfg.HTTP.ShutdownTimeout)
	defer cancel()

	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	s.logger.Info("http server stopped")
	return nil
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyzPingTimeout bounds how long /readyz waits for the DB ping. Kept
// tight (2s) because the load balancer that scrapes /readyz typically
// runs on a few-second cadence; a hung pool can otherwise stall the
// probe and trigger flapping. NewPool's startup ping uses a more
// generous budget (startupPingTimeout) because cold DNS/TLS handshakes
// are an expected one-time cost.
const readyzPingTimeout = 2 * time.Second

// handleReadyz reports 200 only when the backend can serve traffic. The
// only dependency we hard-require is Postgres — a failed ping means
// queries will fail, so we should not advertise readiness. The probe is
// bounded so a hung pool cannot stall the load balancer's health check.
func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
		return
	}
	pingCtx, cancel := context.WithTimeout(r.Context(), readyzPingTimeout)
	defer cancel()
	if err := s.pool.Ping(pingCtx); err != nil {
		s.logger.WarnContext(r.Context(), "readiness probe failed",
			slog.String("dependency", "postgres"),
			slog.Any("error", err))
		httputil.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "unready",
			"reason": "database_unreachable",
		})
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"version": s.build.Version,
		"commit":  s.build.Commit,
		"date":    s.build.Date,
		"go":      runtime.Version(),
	})
}

// tracingMiddleware starts an OpenTelemetry server span for every request.
// W3C tracecontext is extracted from inbound headers if present (so a
// frontend or upstream gateway can propagate a trace into us) and a fresh
// trace is started otherwise. The span name is just the HTTP method —
// chi's route pattern isn't known yet at this point in the chain and
// per-path span names blow up backend cardinality.
func (s *Server) tracingMiddleware() func(http.Handler) http.Handler {
	tracer := otel.Tracer(observability.TracerName)
	propagator := otel.GetTextMapPropagator()
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := propagator.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
			ctx, span := tracer.Start(
				ctx, "HTTP "+r.Method,
				trace.WithSpanKind(trace.SpanKindServer),
				trace.WithAttributes(
					attribute.String("http.method", r.Method),
					attribute.String("http.target", r.URL.Path),
				),
			)
			defer span.End()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// loggerMiddleware attaches request-scoped slog attributes to the context.
// observability.NewContextHandler (installed in NewLogger) reads these
// on every Handle call, so any *slog.Logger in the process — including
// service-owned loggers built at startup — surfaces request_id,
// trace_id, and span_id once it logs with ctx. The session loader
// middleware (package server) further appends user_id / session_id
// after auth resolves.
func (s *Server) loggerMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attrs := []slog.Attr{
				slog.String("request_id", middleware.GetReqID(r.Context())),
			}
			if sc := trace.SpanContextFromContext(r.Context()); sc.IsValid() {
				attrs = append(
					attrs,
					slog.String("trace_id", sc.TraceID().String()),
					slog.String("span_id", sc.SpanID().String()),
				)
			}
			ctx := observability.WithAttrs(r.Context(), attrs...)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// metricsMiddleware records a request counter and a duration histogram per
// (method, route pattern, status code). The route pattern is read from
// chi's RouteContext AFTER ServeHTTP so the label is the matched template
// (e.g. /v1/pages/{pageID}) rather than the concrete path — concrete
// paths would explode label cardinality.
func (s *Server) metricsMiddleware() func(http.Handler) http.Handler {
	if s.metrics == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				route = "unmatched"
			}
			labels := prometheusLabels(r.Method, route, ww.Status())
			s.metrics.HTTPRequestsTotal.With(labels).Inc()
			s.metrics.HTTPRequestDurationSeconds.With(labels).Observe(time.Since(start).Seconds())
		})
	}
}

func prometheusLabels(method, route string, status int) map[string]string {
	return map[string]string{
		"method": method,
		"route":  route,
		"status": strconv.Itoa(status),
	}
}

func (s *Server) requestLogger() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)

			s.logger.LogAttrs(
				r.Context(), slog.LevelInfo, "http request",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", ww.Status()),
				slog.Int("bytes", ww.BytesWritten()),
				slog.Duration("duration", time.Since(start)),
			)
		})
	}
}

func (s *Server) recoverer() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					s.logger.ErrorContext(
						r.Context(), "panic recovered",
						slog.Any("panic", rec),
						slog.String("stack", string(debug.Stack())),
					)
					httputil.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal_error"})
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
