package realtime

import (
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// recordingObserver captures every frame type observed and counts
// abandoned writes. Safe for concurrent use so it can be plugged into
// the hub's read loop.
type recordingObserver struct {
	mu         sync.Mutex
	frames     []string
	abandonedN int
}

func (o *recordingObserver) ObserveFrame(t string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.frames = append(o.frames, t)
}

func (o *recordingObserver) ObserveAbandonedWrite() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.abandonedN++
}

func (o *recordingObserver) snapshot() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := make([]string, len(o.frames))
	copy(out, o.frames)
	return out
}

func (o *recordingObserver) abandonedCount() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.abandonedN
}

// TestFrameTypeLabel covers the pure classifier the read loop uses to
// stamp the metric label before the rate limiter runs.
func TestFrameTypeLabel(t *testing.T) {
	cases := []struct {
		name string
		msg  ClientMessage
		err  error
		want string
	}{
		{"join", ClientMessage{Type: MsgTypeJoin}, nil, MsgTypeJoin},
		{"awareness", ClientMessage{Type: MsgTypeAwareness}, nil, MsgTypeAwareness},
		{"doc-update", ClientMessage{Type: MsgTypeDocUpdate}, nil, MsgTypeDocUpdate},
		{"leave", ClientMessage{Type: MsgTypeLeave}, nil, MsgTypeLeave},
		{"unknown type", ClientMessage{Type: "ping"}, nil, "unknown"},
		{"empty type", ClientMessage{}, nil, "unknown"},
		{"invalid frame", ClientMessage{}, errors.New("boom"), "invalid"},
		{"invalid wins over type", ClientMessage{Type: MsgTypeDocUpdate}, errors.New("boom"), "invalid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, frameTypeLabel(tc.msg, tc.err))
		})
	}
}

// TestHubObserveFrame_NilSafe asserts the no-op path when the hub
// hasn't been wired with an observer — the realtime tests run without
// metrics by default.
func TestHubObserveFrame_NilSafe(t *testing.T) {
	h := &Hub{}
	require.NotPanics(t, func() { h.observeFrame("join") })
}

// TestHubObserveFrame_ForwardsToObserver verifies that once an observer
// is wired via SetFrameObserver, every call lands on it.
func TestHubObserveFrame_ForwardsToObserver(t *testing.T) {
	h := &Hub{}
	o := &recordingObserver{}
	h.SetFrameObserver(o)

	h.observeFrame("doc-update")
	h.observeFrame("awareness")
	h.observeFrame("invalid")

	require.Equal(t, []string{"doc-update", "awareness", "invalid"}, o.snapshot())
}

// TestHubObserveAbandonedWrite_NilSafeAndForwards locks down the C6
// counter wiring: nil-safe when no observer is set, forwards to the
// observer once wired.
func TestHubObserveAbandonedWrite_NilSafeAndForwards(t *testing.T) {
	h := &Hub{}
	require.NotPanics(t, func() { h.observeAbandonedWrite() })

	o := &recordingObserver{}
	h.SetFrameObserver(o)
	h.observeAbandonedWrite()
	h.observeAbandonedWrite()
	require.Equal(t, 2, o.abandonedCount())
}
