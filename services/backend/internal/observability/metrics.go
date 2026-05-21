package observability

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds the Prometheus collectors used across the backend. A single
// instance is built at startup and threaded through DI; tests can build
// their own with a fresh registry to avoid duplicate-registration panics.
//
// Note: the realtime room/connection gauges are NOT stored as standalone
// collectors on this struct — they are emitted lazily by the collector
// installed via RegisterRealtimeStats. Having both standalone gauges AND
// a wrapping collector caused a duplicate-Desc registration panic at boot.
type Metrics struct {
	Registry *prometheus.Registry

	// HTTPRequestsTotal counts inbound HTTP requests, labelled by
	// method, route pattern, and response status code.
	HTTPRequestsTotal *prometheus.CounterVec

	// HTTPRequestDurationSeconds is a histogram of inbound HTTP request
	// durations in seconds, labelled the same way.
	HTTPRequestDurationSeconds *prometheus.HistogramVec

	// RealtimeFramesTotal counts inbound websocket frames, labelled by
	// message type (join / awareness / doc-update / leave / unknown /
	// invalid). Counted before the per-connection rate limiter so the
	// metric reflects what the hub actually parses, including frames
	// that the limiter subsequently drops.
	RealtimeFramesTotal *prometheus.CounterVec

	// RealtimeAbandonedWritesTotal counts doc-update persistence
	// attempts that failed because the client's context was cancelled
	// mid-INSERT. Yjs idempotency means the client retries on
	// reconnect and the document still converges, but a steady ramp
	// here means clients are disconnecting faster than the persist
	// can complete and may indicate network / DB latency trouble.
	RealtimeAbandonedWritesTotal prometheus.Counter
}

// NewMetrics builds the Prometheus collectors, registers them on a fresh
// registry, and includes the standard Go runtime + process collectors so
// /metrics exposes goroutine counts, allocator stats, file descriptor
// counts, and CPU time out of the box.
func NewMetrics() *Metrics {
	reg := prometheus.NewRegistry()

	m := &Metrics{
		Registry: reg,
		HTTPRequestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "flodraw_http_requests_total",
			Help: "Inbound HTTP requests, partitioned by method, route, and status code.",
		}, []string{"method", "route", "status"}),
		HTTPRequestDurationSeconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "flodraw_http_request_duration_seconds",
			Help:    "Inbound HTTP request latency in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "route", "status"}),
		RealtimeFramesTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "flodraw_realtime_frames_total",
			Help: "Inbound websocket frames parsed by the realtime hub, partitioned by client message type. Counted before the rate limiter, so rate-limited frames are still included.",
		}, []string{"type"}),
		RealtimeAbandonedWritesTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "flodraw_realtime_abandoned_writes_total",
			Help: "Doc-update persistence attempts that failed because the client context was cancelled mid-INSERT. Yjs idempotency means the client retries on reconnect; a steady increase here flags network or DB latency trouble.",
		}),
	}

	reg.MustRegister(
		m.HTTPRequestsTotal,
		m.HTTPRequestDurationSeconds,
		m.RealtimeFramesTotal,
		m.RealtimeAbandonedWritesTotal,
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return m
}

// ObserveFrame increments the realtime frame counter for the given client
// message type. Lets *Metrics satisfy realtime.FrameObserver without the
// realtime package importing observability.
func (m *Metrics) ObserveFrame(msgType string) {
	m.RealtimeFramesTotal.WithLabelValues(msgType).Inc()
}

// ObserveAbandonedWrite increments the abandoned-write counter. Called
// from the realtime hub when a doc-update persist is cancelled by ctx
// (the client disconnected mid-INSERT).
func (m *Metrics) ObserveAbandonedWrite() {
	m.RealtimeAbandonedWritesTotal.Inc()
}

// Handler returns an http.Handler that serves the Prometheus exposition
// format scraped from this Metrics instance's registry. Mount on /metrics.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{
		Registry:          m.Registry,
		EnableOpenMetrics: true,
	})
}

// RegisterPGXPool wires a pgxpool stats collector into this registry so
// pool acquisition counts, idle/used connection counts, and wait durations
// are exposed alongside the other backend metrics. Returns the collector
// for tests that want to unregister it.
func (m *Metrics) RegisterPGXPool(pool *pgxpool.Pool) prometheus.Collector {
	c := newPGXPoolCollector(pool)
	m.Registry.MustRegister(c)
	return c
}

// RealtimeStatsFunc is the snapshot signature the realtime hub exposes:
// (rooms, connections). It is called on every scrape.
type RealtimeStatsFunc func() (rooms int, connections int)

// RegisterRealtimeStats wires a custom collector that samples the realtime
// hub on every scrape and emits the room / connection counts as const
// gauge metrics. The hub is the single source of truth; this collector
// owns the *prometheus.Desc values, so there are no standalone gauges
// that could collide with it at registration time.
func (m *Metrics) RegisterRealtimeStats(snapshot RealtimeStatsFunc) {
	if snapshot == nil {
		return
	}
	m.Registry.MustRegister(newRealtimeStatsCollector(snapshot))
}

// pgxPoolCollector implements prometheus.Collector and pulls a fresh
// pgxpool.Stat on every scrape, exposing it as a set of gauges and
// counters. Names mirror pgxpool.Stat methods so the mapping is obvious.
type pgxPoolCollector struct {
	pool *pgxpool.Pool

	acquired      *prometheus.Desc
	idle          *prometheus.Desc
	total         *prometheus.Desc
	constructing  *prometheus.Desc
	maxConns      *prometheus.Desc
	acquireCount  *prometheus.Desc
	canceled      *prometheus.Desc
	emptyAcquires *prometheus.Desc
	newConns      *prometheus.Desc
	maxLifetime   *prometheus.Desc
	maxIdleClosed *prometheus.Desc
	acquireWaitNS *prometheus.Desc
}

func newPGXPoolCollector(pool *pgxpool.Pool) *pgxPoolCollector {
	const ns = "flodraw_pgxpool"
	d := func(name, help string) *prometheus.Desc {
		return prometheus.NewDesc(ns+"_"+name, help, nil, nil)
	}
	return &pgxPoolCollector{
		pool:          pool,
		acquired:      d("acquired_conns", "Connections currently checked out of the pool."),
		idle:          d("idle_conns", "Connections currently idle in the pool."),
		total:         d("total_conns", "Total connections currently held by the pool (idle + acquired + constructing)."),
		constructing:  d("constructing_conns", "Connections currently being constructed."),
		maxConns:      d("max_conns", "Configured maximum pool size."),
		acquireCount:  d("acquire_count_total", "Cumulative number of successful Acquire calls."),
		canceled:      d("canceled_acquires_total", "Cumulative Acquire calls cancelled by ctx before completion."),
		emptyAcquires: d("empty_acquires_total", "Cumulative Acquire calls that had to wait for a free connection."),
		newConns:      d("new_conns_total", "Cumulative new connections opened by the pool."),
		maxLifetime:   d("max_lifetime_destroy_total", "Cumulative connections destroyed because they exceeded max lifetime."),
		maxIdleClosed: d("max_idle_destroy_total", "Cumulative connections destroyed because they exceeded max idle time."),
		acquireWaitNS: d("acquire_wait_ns_total", "Cumulative nanoseconds spent waiting for a connection from the pool."),
	}
}

func (c *pgxPoolCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.acquired
	ch <- c.idle
	ch <- c.total
	ch <- c.constructing
	ch <- c.maxConns
	ch <- c.acquireCount
	ch <- c.canceled
	ch <- c.emptyAcquires
	ch <- c.newConns
	ch <- c.maxLifetime
	ch <- c.maxIdleClosed
	ch <- c.acquireWaitNS
}

func (c *pgxPoolCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.pool.Stat()
	gauge := func(d *prometheus.Desc, v float64) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v)
	}
	counter := func(d *prometheus.Desc, v float64) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.CounterValue, v)
	}
	gauge(c.acquired, float64(s.AcquiredConns()))
	gauge(c.idle, float64(s.IdleConns()))
	gauge(c.total, float64(s.TotalConns()))
	gauge(c.constructing, float64(s.ConstructingConns()))
	gauge(c.maxConns, float64(s.MaxConns()))
	counter(c.acquireCount, float64(s.AcquireCount()))
	counter(c.canceled, float64(s.CanceledAcquireCount()))
	counter(c.emptyAcquires, float64(s.EmptyAcquireCount()))
	counter(c.newConns, float64(s.NewConnsCount()))
	counter(c.maxLifetime, float64(s.MaxLifetimeDestroyCount()))
	counter(c.maxIdleClosed, float64(s.MaxIdleDestroyCount()))
	counter(c.acquireWaitNS, float64(s.AcquireDuration().Nanoseconds()))
}

// realtimeStatsCollector samples the hub on every scrape and emits const
// gauges. The Desc values are owned here (not shared with any standalone
// Gauge collector) so registering this on a registry that already has
// the other observability metrics cannot trigger a duplicate-Desc panic.
type realtimeStatsCollector struct {
	snapshot  RealtimeStatsFunc
	roomsDesc *prometheus.Desc
	connsDesc *prometheus.Desc
}

func newRealtimeStatsCollector(snapshot RealtimeStatsFunc) *realtimeStatsCollector {
	return &realtimeStatsCollector{
		snapshot: snapshot,
		roomsDesc: prometheus.NewDesc(
			"flodraw_realtime_rooms",
			"Number of active collaboration rooms.",
			nil, nil,
		),
		connsDesc: prometheus.NewDesc(
			"flodraw_realtime_connections",
			"Number of active collaboration websocket connections across all rooms.",
			nil, nil,
		),
	}
}

func (c *realtimeStatsCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.roomsDesc
	ch <- c.connsDesc
}

func (c *realtimeStatsCollector) Collect(ch chan<- prometheus.Metric) {
	rooms, conns := c.snapshot()
	ch <- prometheus.MustNewConstMetric(c.roomsDesc, prometheus.GaugeValue, float64(rooms))
	ch <- prometheus.MustNewConstMetric(c.connsDesc, prometheus.GaugeValue, float64(conns))
}
