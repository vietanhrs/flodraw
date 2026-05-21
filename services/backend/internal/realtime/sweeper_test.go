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

// TestHubJoinOrCreateRoom_AtomicAgainstSweep guards against the
// create-branch race: getOrCreateRoom used to publish a room into
// h.rooms BEFORE the first room.add(conn) call. Between the two, the
// idle-room sweeper saw size() == 0 and dropped the entry. The next
// joiner for the same page would create a fresh room and broadcasts
// would split.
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

// TestHubJoinOrCreateRoom_AtomicAgainstLastLeave guards the
// existing-branch counterpart: when the LAST conn in a room leaves it
// fires onEmpty, which takes h.mu and deletes the entry on size==0. If
// joinOrCreateRoom released h.mu before its r.add, the joiner could
// look up the room, drop h.mu, and then race onEmpty to it — onEmpty
// wins, deletes the entry, joiner's add then runs on an orphan Room.
// The next client for the same page would create a fresh room and
// split presence.
//
// The fix is to hold h.mu through r.add. The test simulates the race
// directly: for each iteration, seed a room with one conn, then run
// (seed.leave) and (joiner.join) concurrently and assert the
// joiner's returned room is in the registry — never orphaned.
func TestHubJoinOrCreateRoom_AtomicAgainstLastLeave(t *testing.T) {
	t.Parallel()

	h := &Hub{
		rooms:           map[uuid.UUID]*Room{},
		maxConnsPerRoom: defaultMaxConnsPerRoom,
	}

	const iterations = 2000
	for i := 0; i < iterations; i++ {
		pageID := uuid.New()

		// Seed the room with one conn so we hit the existing branch.
		seed := testConn("Seed", "editor")
		_, outcome := h.joinOrCreateRoom(pageID, seed)
		require.Equal(t, addOK, outcome, "iter %d: seed join failed", i)

		// Race: seed leaves (last conn, triggers onEmpty → delete)
		// while a joiner enters joinOrCreateRoom for the same page.
		joiner := testConn("J", "editor")
		var (
			joinedRoom  *Room
			joinOutcome addOutcome
			wg          sync.WaitGroup
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			h.mu.RLock()
			seeded := h.rooms[pageID]
			h.mu.RUnlock()
			if seeded != nil {
				seeded.remove(seed)
			}
		}()
		go func() {
			defer wg.Done()
			joinedRoom, joinOutcome = h.joinOrCreateRoom(pageID, joiner)
		}()
		wg.Wait()

		require.Equal(t, addOK, joinOutcome, "iter %d: joiner outcome", i)
		require.NotNil(t, joinedRoom, "iter %d: joiner did not get a room", i)

		// Whatever the interleaving, the room the joiner ended up in
		// MUST be the one in the registry — never an orphan.
		h.mu.RLock()
		registered, ok := h.rooms[pageID]
		h.mu.RUnlock()
		require.True(t, ok, "iter %d: joiner's room is not registered (orphaned)", i)
		require.Same(t, joinedRoom, registered,
			"iter %d: registry holds a different Room than joinOrCreateRoom returned — split presence bug", i)
		require.GreaterOrEqual(t, joinedRoom.size(), 1, "iter %d: registered room has zero conns", i)

		// Cleanup so the next iteration starts from a known state.
		joinedRoom.remove(joiner)
	}
}
