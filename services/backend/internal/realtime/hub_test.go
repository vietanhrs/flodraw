package realtime

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// cooperativeCollaborationRepo simulates a CRDT update log that supports
// the new Phase-A / Phase-B handleJoin contract: the first
// ListUpdatesAfter call (Phase A) blocks on releaseList so the test can
// wedge a concurrent doc-update between Phase A and Phase B. Subsequent
// ListUpdatesAfter calls (Phase B catch-up + any further pagination)
// return synchronously over the in-memory updates slice, so the joiner
// actually sees rows appended during Phase A.
type cooperativeCollaborationRepo struct {
	mu      sync.Mutex
	updates []repository.CollaborationUpdate

	listCalls        atomic.Int32
	firstListEntered chan struct{}
	releaseFirstList chan struct{}

	appendOnce   sync.Once
	appendCalled chan struct{}
}

func newCooperativeCollaborationRepo() *cooperativeCollaborationRepo {
	return &cooperativeCollaborationRepo{
		firstListEntered: make(chan struct{}),
		releaseFirstList: make(chan struct{}),
		appendCalled:     make(chan struct{}),
	}
}

func (r *cooperativeCollaborationRepo) GetState(context.Context, repository.Querier, uuid.UUID) (repository.CollaborationState, error) {
	return repository.CollaborationState{}, repository.ErrNotFound
}

func (r *cooperativeCollaborationRepo) ListUpdatesAfter(_ context.Context, _ repository.Querier, _ uuid.UUID, minID int64, limit int) ([]repository.CollaborationUpdate, error) {
	if r.listCalls.Add(1) == 1 {
		close(r.firstListEntered)
		<-r.releaseFirstList
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]repository.CollaborationUpdate, 0)
	for _, u := range r.updates {
		if u.ID > minID {
			out = append(out, u)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (r *cooperativeCollaborationRepo) AppendUpdate(_ context.Context, _ repository.Querier, pageID, userID uuid.UUID, provider string, data []byte) (repository.CollaborationUpdate, error) {
	r.mu.Lock()
	id := int64(len(r.updates)) + 1
	u := repository.CollaborationUpdate{
		ID:         id,
		PageID:     pageID,
		UserID:     userID,
		Provider:   provider,
		UpdateData: data,
	}
	r.updates = append(r.updates, u)
	r.mu.Unlock()
	r.appendOnce.Do(func() { close(r.appendCalled) })
	return u, nil
}

// TestHandleJoinPhaseACatchesUpUpdatesAppendedDuringReplay locks down
// the post-C3 contract: handleJoin's bulk replay (Phase A) runs WITHOUT
// holding room.historyMu, so a concurrent peer doc-update may persist
// while the joiner is still catching up. Phase B then re-acquires
// historyMu, runs a catch-up SELECT, and enqueues anything that arrived
// between the two phases — so the joiner never misses an update.
//
// Concretely we wedge an editor's doc-update between Phase A and Phase B
// and verify the joiner ends up with the doc-update in its sendCh.
func TestHandleJoinPhaseACatchesUpUpdatesAppendedDuringReplay(t *testing.T) {
	t.Parallel()

	pageID := uuid.New()
	repo := newCooperativeCollaborationRepo()
	hub := &Hub{
		repo:   repo,
		logger: discardLogger(),
	}
	room := newRoom(pageID, nil)
	editor := testConn("Editor", "owner")
	joiner := testConn("Joiner", "editor")
	require.Equal(t, addOK, room.add(editor))
	require.Equal(t, addOK, room.add(joiner))
	require.True(t, room.markJoined(editor.id))

	joinDone := make(chan error, 1)
	go func() {
		joinDone <- hub.handleJoin(context.Background(), room, joiner, pageID, ClientMessage{
			Type:        MsgTypeJoin,
			DisplayName: "Joiner",
		})
	}()

	// Wait for handleJoin to enter Phase A (the first ListUpdatesAfter).
	select {
	case <-repo.firstListEntered:
	case <-time.After(time.Second):
		t.Fatal("join did not enter Phase A replay")
	}

	// Fire a doc-update concurrently. Under the new contract this is
	// NOT blocked by Phase A; it should persist and complete on its own.
	updateDone := make(chan error, 1)
	updatePayload := base64.StdEncoding.EncodeToString([]byte{0xCA, 0xFE})
	go func() {
		updateDone <- hub.handleDocUpdate(context.Background(), room, editor, pageID, ClientMessage{
			Type:   MsgTypeDocUpdate,
			Update: updatePayload,
		})
	}()

	// The doc-update must reach AppendUpdate even though Phase A is
	// still blocked on releaseFirstList — verifies the lock window was
	// indeed moved out of the replay path.
	select {
	case <-repo.appendCalled:
	case <-time.After(time.Second):
		t.Fatal("doc-update did not append while Phase A was blocked — historyMu still gates replay?")
	}

	// Unblock Phase A. Phase B's catch-up call then sees the appended
	// row and enqueues it on the joiner.
	close(repo.releaseFirstList)
	require.NoError(t, <-joinDone)
	require.NoError(t, <-updateDone)

	// Expected sendCh contents for the joiner: joined, doc-update from
	// Phase B catch-up (id=1), presence-list. Order matters: the
	// catch-up is enqueued inside Phase B before the presence-list.
	joined := readQueuedMessage(t, joiner)
	require.Equal(t, MsgTypeJoined, joined.Type)

	docUpdate := readQueuedMessage(t, joiner)
	require.Equal(t, MsgTypeDocUpdate, docUpdate.Type, "Phase B catch-up should enqueue the appended doc-update")
	assert.Equal(t, updatePayload, docUpdate.Update)
	require.NotNil(t, docUpdate.UpdateID)
	assert.Equal(t, int64(1), *docUpdate.UpdateID)

	presence := readQueuedMessage(t, joiner)
	require.Equal(t, MsgTypePresenceList, presence.Type)
	require.Len(t, presence.Presences, 1)
	assert.Equal(t, editor.id, presence.Presences[0].ConnectionID)
}

func TestHandleDisconnectBroadcastsNullAwarenessToPeers(t *testing.T) {
	t.Parallel()

	room := newRoom(uuid.New(), nil)
	peer := testConn("Peer", "owner")
	leaver := testConn("Leaver", "editor")
	require.Equal(t, addOK, room.add(peer))
	require.Equal(t, addOK, room.add(leaver))
	require.True(t, room.markJoined(peer.id))
	require.True(t, room.markJoined(leaver.id))

	hub := &Hub{}
	hub.handleDisconnect(room, leaver)

	msg := readQueuedMessage(t, peer)
	require.Equal(t, MsgTypeAwareness, msg.Type)
	assert.Equal(t, leaver.id, msg.ConnectionID)
	assert.Equal(t, leaver.user.ID.String(), msg.UserID)
	assert.Equal(t, json.RawMessage("null"), msg.Awareness)
	assert.Empty(t, room.presences(peer.id))
}

func TestHandleAwarenessStoresAndBroadcastsPayload(t *testing.T) {
	t.Parallel()

	room := newRoom(uuid.New(), nil)
	sender := testConn("Sender", "owner")
	peer := testConn("Peer", "editor")
	require.Equal(t, addOK, room.add(sender))
	require.Equal(t, addOK, room.add(peer))
	require.True(t, room.markJoined(sender.id))
	require.True(t, room.markJoined(peer.id))

	payload := json.RawMessage(`{"cursor":{"x":12,"y":34},"selection":["block-1"]}`)
	hub := &Hub{}
	hub.handleAwareness(room, sender, ClientMessage{
		Type:      MsgTypeAwareness,
		Awareness: payload,
	})

	msg := readQueuedMessage(t, peer)
	require.Equal(t, MsgTypeAwareness, msg.Type)
	assert.Equal(t, sender.id, msg.ConnectionID)
	assert.Equal(t, payload, msg.Awareness)

	presences := room.presences(peer.id)
	require.Len(t, presences, 1)
	assert.Equal(t, sender.id, presences[0].ConnectionID)
	assert.Equal(t, payload, presences[0].Awareness)
}

func TestHandleDocUpdateRejectsInvalidBase64(t *testing.T) {
	t.Parallel()

	room := newRoom(uuid.New(), nil)
	conn := testConn("Sender", "owner")
	require.Equal(t, addOK, room.add(conn))
	require.True(t, room.markJoined(conn.id))

	hub := &Hub{}
	require.NoError(t, hub.handleDocUpdate(context.Background(), room, conn, uuid.New(), ClientMessage{
		Type:   MsgTypeDocUpdate,
		Update: "not base64!",
	}))

	msg := readQueuedMessage(t, conn)
	require.Equal(t, MsgTypeError, msg.Type)
	assert.Equal(t, ErrCodeInvalidMessage, msg.Code)
	assert.Contains(t, msg.Message, "base64")
}

// TestRoomAddDistinguishesCapacityFromDuplicate locks in the atomic
// contract of Room.add: capacity is checked AND the conn is inserted
// under one mutex acquisition, so concurrent joiners filling the last
// slot can never sneak through as duplicate-id failures (which would
// emit StatusInternalError instead of kicked{room_full}).
func TestRoomAddDistinguishesCapacityFromDuplicate(t *testing.T) {
	t.Parallel()

	room := newRoom(uuid.New(), nil)
	room.maxConns = 2

	a := testConn("A", "owner")
	b := testConn("B", "editor")
	c := testConn("C", "editor")

	require.Equal(t, addOK, room.add(a))
	require.Equal(t, addOK, room.add(b))
	require.Equal(t, addAtCap, room.add(c), "third conn must trip addAtCap, not addDuplicate")

	// Re-adding an existing id returns addDuplicate even when the room
	// is otherwise full — capacity check is logically distinct from
	// uniqueness check.
	require.Equal(t, addAtCap, room.add(a),
		"capacity rejection beats duplicate rejection when both apply")

	// Free a slot, then re-adding the same id should be addDuplicate.
	room.remove(b)
	require.Equal(t, addDuplicate, room.add(a))
}

// TestRoomAddIsAtomicUnderConcurrentJoiners exercises many goroutines
// racing to add into a small room. The invariants:
//   - Exactly maxConns goroutines see addOK.
//   - The rest see addAtCap (never addDuplicate, never a stale "true").
//   - len(room.conns) equals maxConns at the end.
func TestRoomAddIsAtomicUnderConcurrentJoiners(t *testing.T) {
	t.Parallel()

	const cap = 4
	const attempts = 32
	room := newRoom(uuid.New(), nil)
	room.maxConns = cap

	results := make(chan addOutcome, attempts)
	var wg sync.WaitGroup
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- room.add(testConn("X", "editor"))
		}()
	}
	wg.Wait()
	close(results)

	var ok, atCap, dup int
	for r := range results {
		switch r {
		case addOK:
			ok++
		case addAtCap:
			atCap++
		case addDuplicate:
			dup++
		}
	}
	assert.Equal(t, cap, ok, "exactly cap joiners should succeed")
	assert.Equal(t, attempts-cap, atCap, "the rest must be rejected as room-full")
	assert.Zero(t, dup, "fresh conn ids must never collide")
	assert.Equal(t, cap, room.size())
}

func testConn(displayName, role string) *Conn {
	return newConn(nil, repository.User{
		ID:          uuid.New(),
		DisplayName: displayName,
	}, role, discardLogger())
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func readQueuedMessage(t *testing.T, conn *Conn) ServerMessage {
	t.Helper()
	select {
	case msg := <-conn.sendCh:
		return msg
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for queued server message")
		return ServerMessage{}
	}
}
