package realtime

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

type blockingCollaborationRepo struct {
	listEntered  chan struct{}
	releaseList  chan struct{}
	appendCalled chan struct{}
	appendOnce   sync.Once
}

func newBlockingCollaborationRepo() *blockingCollaborationRepo {
	return &blockingCollaborationRepo{
		listEntered:  make(chan struct{}),
		releaseList:  make(chan struct{}),
		appendCalled: make(chan struct{}),
	}
}

func (r *blockingCollaborationRepo) GetState(context.Context, repository.Querier, uuid.UUID) (repository.CollaborationState, error) {
	return repository.CollaborationState{}, repository.ErrNotFound
}

func (r *blockingCollaborationRepo) ListUpdatesAfter(context.Context, repository.Querier, uuid.UUID, int64) ([]repository.CollaborationUpdate, error) {
	close(r.listEntered)
	<-r.releaseList
	return nil, nil
}

func (r *blockingCollaborationRepo) AppendUpdate(_ context.Context, _ repository.Querier, pageID, userID uuid.UUID, provider string, data []byte) (repository.CollaborationUpdate, error) {
	r.appendOnce.Do(func() { close(r.appendCalled) })
	return repository.CollaborationUpdate{
		ID:         1,
		PageID:     pageID,
		UserID:     userID,
		Provider:   provider,
		UpdateData: data,
	}, nil
}

func TestHandleJoinSerializesReplayBeforeLiveUpdates(t *testing.T) {
	t.Parallel()

	pageID := uuid.New()
	repo := newBlockingCollaborationRepo()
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

	select {
	case <-repo.listEntered:
	case <-time.After(time.Second):
		t.Fatal("join did not start history replay")
	}

	updateDone := make(chan error, 1)
	updatePayload := base64.StdEncoding.EncodeToString([]byte{0xCA, 0xFE})
	go func() {
		updateDone <- hub.handleDocUpdate(context.Background(), room, editor, pageID, ClientMessage{
			Type:   MsgTypeDocUpdate,
			Update: updatePayload,
		})
	}()

	select {
	case <-repo.appendCalled:
		t.Fatal("doc update appended while join replay was still in progress")
	case <-time.After(100 * time.Millisecond):
	}

	close(repo.releaseList)
	require.NoError(t, <-joinDone)
	require.NoError(t, <-updateDone)

	joined := readQueuedMessage(t, joiner)
	require.Equal(t, MsgTypeJoined, joined.Type)
	presence := readQueuedMessage(t, joiner)
	require.Equal(t, MsgTypePresenceList, presence.Type)
	require.Len(t, presence.Presences, 1)
	assert.Equal(t, editor.id, presence.Presences[0].ConnectionID)
	docUpdate := readQueuedMessage(t, joiner)
	require.Equal(t, MsgTypeDocUpdate, docUpdate.Type)
	assert.Equal(t, updatePayload, docUpdate.Update)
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
	room.remove(b.id)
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
