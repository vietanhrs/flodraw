package realtime

import (
	"context"
	"sync"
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

// TestHubJoinOrCreateRoom_AtomicAgainstSweep guards against the race
// the audit caught: getOrCreateRoom used to publish a room into h.rooms
// BEFORE the first room.add(conn) call. Between the two, the idle-room
// sweeper saw size() == 0 and dropped the entry. The next joiner for
// the same page would create a fresh room and broadcasts would split.
//
// The fix is in joinOrCreateRoom — pre-add the conn under h.mu before
// inserting into h.rooms. The test races a sweeper goroutine against
// repeated joins and asserts that for any given pageID we never end
// up with multiple distinct Room pointers landing in different
// goroutines' Serve paths.
func TestHubJoinOrCreateRoom_AtomicAgainstSweep(t *testing.T) {
	t.Parallel()

	h := &Hub{
		rooms:           map[uuid.UUID]*Room{},
		maxConnsPerRoom: defaultMaxConnsPerRoom,
	}

	stop := make(chan struct{})
	var sweepWG sync.WaitGroup
	sweepWG.Add(1)
	go func() {
		defer sweepWG.Done()
		// Hammer the sweep loop as fast as possible to maximise the
		// chance of catching the bad interleaving the audit flagged.
		for {
			select {
			case <-stop:
				return
			default:
				h.sweepIdleRooms()
			}
		}
	}()

	const iterations = 2000
	for i := 0; i < iterations; i++ {
		pageID := uuid.New()
		conn := testConn("J", "editor")
		room, outcome := h.joinOrCreateRoom(pageID, conn)
		require.Equal(t, addOK, outcome, "iteration %d: joinOrCreateRoom should always succeed for a fresh page", i)
		require.NotNil(t, room)

		// Two invariants together pin down the fix:
		//   1) The room is in the registry (sweep cannot have erased
		//      it before we can use it).
		//   2) The room's size is >= 1 the instant we observe it —
		//      that is, the conn was inserted UNDER h.mu, not after
		//      it. The size check is what would have flagged the
		//      pre-fix race: the old code published a size-0 room
		//      and the sweep could drop it before add ran.
		h.mu.RLock()
		registered, ok := h.rooms[pageID]
		h.mu.RUnlock()
		require.True(t, ok, "iteration %d: fresh room missing from registry", i)
		require.Same(t, room, registered, "iteration %d: registry holds a different Room than joinOrCreateRoom returned", i)
		require.GreaterOrEqual(t, room.size(), 1, "iteration %d: registry exposed a zero-conn room — sweeper race window still open", i)

		// Tear down so the next iteration's sweep doesn't blow up the
		// map. remove fires onEmpty → deletes the entry under h.mu.
		room.remove(conn)
	}

	close(stop)
	sweepWG.Wait()
}
