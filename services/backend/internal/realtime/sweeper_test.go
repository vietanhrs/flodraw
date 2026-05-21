package realtime

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestHubSweepIdleRooms_DropsZeroSizedRooms locks down the C7 defensive
// sweep: a room whose conn map went to zero without onEmpty firing
// (e.g. a future bug skips the defer) must still be collected by the
// periodic sweeper.
func TestHubSweepIdleRooms_DropsZeroSizedRooms(t *testing.T) {
	t.Parallel()

	h := &Hub{rooms: map[uuid.UUID]*Room{}}

	zeroRoom := newRoom(uuid.New(), nil)
	occupiedRoom := newRoom(uuid.New(), nil)
	occupiedRoom.add(testConn("Editor", "editor"))

	h.rooms[zeroRoom.PageID()] = zeroRoom
	h.rooms[occupiedRoom.PageID()] = occupiedRoom
	require.Len(t, h.rooms, 2)

	h.sweepIdleRooms()

	require.Len(t, h.rooms, 1, "zero-conn room must be swept")
	_, occupiedStillThere := h.rooms[occupiedRoom.PageID()]
	require.True(t, occupiedStillThere, "occupied room must survive the sweep")
}

// TestHubRun_StopsOnCtxCancel verifies Run exits promptly when its ctx
// is cancelled — important so the cmd shutdown path doesn't dangle a
// background goroutine after SIGTERM.
func TestHubRun_StopsOnCtxCancel(t *testing.T) {
	t.Parallel()

	h := &Hub{rooms: map[uuid.UUID]*Room{}}
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		h.runWithSweepInterval(ctx, 10*time.Millisecond)
		close(done)
	}()

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not exit within 1s of ctx cancellation")
	}
}
