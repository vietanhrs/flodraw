package observability_test

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/observability"
)

// TestNewMetrics_AndRegisterRealtimeStats_NoDuplicateRegistration guards
// the original bug: NewMetrics + RegisterRealtimeStats used to register
// the realtime room/conn gauges twice (once as standalone Gauges, once
// inside the snapshot collector). The second registration panicked at
// boot. We assert no panic, then verify the snapshot makes it out.
func TestNewMetrics_AndRegisterRealtimeStats_NoDuplicateRegistration(t *testing.T) {
	require.NotPanics(t, func() {
		m := observability.NewMetrics()
		m.RegisterRealtimeStats(func() (rooms int, connections int) {
			return 3, 7
		})
	})
}

// TestRealtimeStatsCollector_EmitsSnapshot verifies the collector reads
// the snapshot function on every Gather() and emits both gauges.
func TestRealtimeStatsCollector_EmitsSnapshot(t *testing.T) {
	m := observability.NewMetrics()
	calls := 0
	m.RegisterRealtimeStats(func() (int, int) {
		calls++
		return 2, 5
	})

	got, err := m.Registry.Gather()
	require.NoError(t, err)

	var rooms, conns float64
	var sawRooms, sawConns bool
	for _, mf := range got {
		switch mf.GetName() {
		case "flodraw_realtime_rooms":
			sawRooms = true
			rooms = mf.GetMetric()[0].GetGauge().GetValue()
		case "flodraw_realtime_connections":
			sawConns = true
			conns = mf.GetMetric()[0].GetGauge().GetValue()
		}
	}
	require.True(t, sawRooms, "flodraw_realtime_rooms missing from gather output")
	require.True(t, sawConns, "flodraw_realtime_connections missing from gather output")
	require.Equal(t, 2.0, rooms)
	require.Equal(t, 5.0, conns)
	require.Equal(t, 1, calls, "snapshot should be invoked exactly once per Gather")
}

// TestObserveFrame_IncrementsByType verifies the frame counter is
// labelled by type and accumulates as expected.
func TestObserveFrame_IncrementsByType(t *testing.T) {
	m := observability.NewMetrics()
	m.ObserveFrame("doc-update")
	m.ObserveFrame("doc-update")
	m.ObserveFrame("awareness")

	doc := testutil.ToFloat64(m.RealtimeFramesTotal.WithLabelValues("doc-update"))
	awareness := testutil.ToFloat64(m.RealtimeFramesTotal.WithLabelValues("awareness"))
	require.Equal(t, 2.0, doc)
	require.Equal(t, 1.0, awareness)
}

// TestMetricsRegistry_ExposesExpectedMetrics asserts every expected
// metric name shows up in the registry's gather output. Guards against
// accidentally dropping a collector during a future refactor.
func TestMetricsRegistry_ExposesExpectedMetrics(t *testing.T) {
	m := observability.NewMetrics()
	m.RegisterRealtimeStats(func() (int, int) { return 0, 0 })
	m.ObserveFrame("join")
	m.HTTPRequestsTotal.WithLabelValues("GET", "/v1/me", "200").Inc()
	m.HTTPRequestDurationSeconds.WithLabelValues("GET", "/v1/me", "200").Observe(0.01)

	for _, name := range []string{
		"flodraw_http_requests_total",
		"flodraw_http_request_duration_seconds",
		"flodraw_realtime_frames_total",
		"flodraw_realtime_rooms",
		"flodraw_realtime_connections",
	} {
		count, err := testutil.GatherAndCount(m.Registry, name)
		require.NoError(t, err)
		require.GreaterOrEqual(t, count, 1, "metric %q missing from registry", name)
	}
}
