package realtime

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

type collaborationRepository interface {
	GetState(context.Context, repository.Querier, uuid.UUID) (repository.CollaborationState, error)
	ListUpdatesAfter(context.Context, repository.Querier, uuid.UUID, int64) ([]repository.CollaborationUpdate, error)
	AppendUpdate(context.Context, repository.Querier, uuid.UUID, uuid.UUID, string, []byte) (repository.CollaborationUpdate, error)
}

type pageProjectionRepository interface {
	ProjectPageSnapshot(context.Context, repository.Querier, uuid.UUID, uuid.UUID, json.RawMessage, *string) (repository.Page, error)
}

// Hub owns per-page realtime rooms. It is safe for concurrent use.
//
// Lifecycle:
//   - HTTP layer accepts the websocket and calls Serve, passing the
//     authenticated user and resolved team role.
//   - Hub creates the room on first connect, runs the read/write loops, and
//     removes the room when the last connection leaves.
//
// Hub does NOT own auth/CSRF/Origin — those are enforced before Serve is
// reached. See server.handleCollaboration.
type Hub struct {
	pool   *pgxpool.Pool
	repo   collaborationRepository
	pages  pageProjectionRepository
	logger *slog.Logger

	mu    sync.RWMutex
	rooms map[uuid.UUID]*Room
}

// NewHub builds a Hub with the given persistence layer.
func NewHub(pool *pgxpool.Pool, repo *repository.PageCollaborationRepo, pages *repository.PageRepo, logger *slog.Logger) *Hub {
	return &Hub{
		pool:   pool,
		repo:   repo,
		pages:  pages,
		logger: logger,
		rooms:  make(map[uuid.UUID]*Room),
	}
}

// IsRoomActive reports whether a room with at least one live connection
// exists for pageID. Used by PATCH /v1/pages/{id} to return 409 when an
// editor is actively collaborating on the page.
func (h *Hub) IsRoomActive(pageID uuid.UUID) bool {
	h.mu.RLock()
	r, ok := h.rooms[pageID]
	h.mu.RUnlock()
	if !ok {
		return false
	}
	return r.size() > 0
}

// getOrCreateRoom returns the room for pageID, creating it lazily. The
// onEmpty callback removes the room from the registry under the same lock
// so a brand-new joiner cannot race a teardown.
func (h *Hub) getOrCreateRoom(pageID uuid.UUID) *Room {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r, ok := h.rooms[pageID]; ok {
		return r
	}
	r := newRoom(pageID, func() {
		h.mu.Lock()
		// Only drop the room if it is still empty under the write lock
		// — between the unlock in Room.remove and re-acquiring here, a
		// new joiner could have arrived.
		if room, ok := h.rooms[pageID]; ok && room.size() == 0 {
			delete(h.rooms, pageID)
		}
		h.mu.Unlock()
	})
	h.rooms[pageID] = r
	return r
}

// Serve attaches an already-accepted websocket to the page's room and runs
// the connection lifecycle until the peer disconnects or ctx is cancelled.
// Serve always closes ws before returning.
func (h *Hub) Serve(ctx context.Context, ws *websocket.Conn, pageID uuid.UUID, user repository.User, role string) {
	conn := newConn(ws, user, role, h.logger)
	room := h.getOrCreateRoom(pageID)
	if !room.add(conn) {
		conn.closeWithReason(websocket.StatusInternalError, "duplicate connection id")
		return
	}
	defer conn.closeWithReason(websocket.StatusNormalClosure, "session ended")
	defer h.handleDisconnect(room, conn)

	// Bound the read/write loops to the request lifetime.
	loopCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	go conn.runWritePump(loopCtx)

	if err := h.runReadLoop(loopCtx, room, conn, pageID); err != nil {
		if !errors.Is(err, errConnClosed) {
			h.logger.Debug("ws read loop exited with error",
				slog.String("connection_id", conn.id),
				slog.String("page_id", pageID.String()),
				slog.Any("error", err))
		}
	}
}

func (h *Hub) handleDisconnect(room *Room, conn *Conn) {
	removed, wasJoined := room.remove(conn.id)
	if !removed || !wasJoined {
		return
	}
	room.broadcast(ServerMessage{
		Type:         MsgTypeAwareness,
		ConnectionID: conn.id,
		UserID:       conn.user.ID.String(),
		DisplayName:  conn.effectiveDisplayName(),
		Role:         conn.role,
		Awareness:    json.RawMessage("null"),
	}, conn.id)
}

// runReadLoop dispatches incoming frames by message type. The first frame
// must be MsgTypeJoin; later frames operate on the joined connection. The
// loop returns when the peer closes, ctx is cancelled, or an unrecoverable
// error occurs.
func (h *Hub) runReadLoop(ctx context.Context, room *Room, conn *Conn, pageID uuid.UUID) error {
	for {
		msg, err := conn.readNext(ctx)
		if err != nil {
			if errors.Is(err, errInvalidFrame) {
				conn.writeError(ErrCodeInvalidMessage, "frame could not be decoded as a client message")
				continue
			}
			return err
		}
		switch msg.Type {
		case MsgTypeJoin:
			if err := h.handleJoin(ctx, room, conn, pageID, msg); err != nil {
				return err
			}
		case MsgTypeAwareness:
			h.handleAwareness(room, conn, msg)
		case MsgTypeDocUpdate:
			if err := h.handleDocUpdate(ctx, room, conn, pageID, msg); err != nil {
				return err
			}
		case MsgTypeLeave:
			// Client signalled a clean leave — close from our side so
			// the remote sees a normal close frame.
			return errConnClosed
		default:
			conn.writeError(ErrCodeInvalidMessage, "unknown message type")
		}
	}
}

// handleJoin completes the join handshake: stash client metadata, send
// the joined envelope with the latest persisted state + replay of newer
// updates, push the current presence list, and notify other room members
// that a new presence joined.
func (h *Hub) handleJoin(ctx context.Context, room *Room, conn *Conn, pageID uuid.UUID, msg ClientMessage) error {
	if conn.joined {
		conn.writeError(ErrCodeAlreadyJoined, "join already accepted on this connection")
		return nil
	}
	conn.displayName = msg.DisplayName
	conn.color = msg.Color

	room.historyMu.Lock()
	defer room.historyMu.Unlock()

	// Pull the latest compacted state row (if any) plus updates beyond
	// its state_version. The client merges them via the CRDT library.
	state, stateErr := h.repo.GetState(ctx, h.pool, pageID)
	var minID int64
	joined := ServerMessage{
		Type:         MsgTypeJoined,
		ConnectionID: conn.id,
		UserID:       conn.user.ID.String(),
		DisplayName:  conn.effectiveDisplayName(),
		Role:         conn.role,
	}
	if stateErr == nil {
		v := state.StateVersion
		joined.StateVersion = &v
		joined.State = base64.StdEncoding.EncodeToString(state.State)
		minID = state.StateVersion
	} else if !errors.Is(stateErr, repository.ErrNotFound) {
		h.logger.Error("load collaboration state",
			slog.String("page_id", pageID.String()),
			slog.Any("error", stateErr))
		conn.writeError(ErrCodeInternal, "failed to load collaboration state")
		return stateErr
	}
	conn.enqueue(joined)

	updates, err := h.repo.ListUpdatesAfter(ctx, h.pool, pageID, minID)
	if err != nil {
		h.logger.Error("list collaboration updates",
			slog.String("page_id", pageID.String()),
			slog.Any("error", err))
		conn.writeError(ErrCodeInternal, "failed to load collaboration history")
		return err
	}
	for _, u := range updates {
		id := u.ID
		conn.enqueue(ServerMessage{
			Type:     MsgTypeDocUpdate,
			UserID:   u.UserID.String(),
			Update:   base64.StdEncoding.EncodeToString(u.UpdateData),
			UpdateID: &id,
		})
	}

	// Tell the newcomer who is already in the room (excluding self).
	conn.enqueue(ServerMessage{
		Type:      MsgTypePresenceList,
		Presences: room.presences(conn.id),
	})

	if !room.markJoined(conn.id) {
		return errConnClosed
	}

	// Tell everyone else that a new presence joined. Using an awareness
	// envelope keeps the protocol surface flat — clients render presence
	// updates from a single message type.
	room.broadcast(ServerMessage{
		Type:         MsgTypeAwareness,
		ConnectionID: conn.id,
		UserID:       conn.user.ID.String(),
		DisplayName:  conn.effectiveDisplayName(),
		Role:         conn.role,
		Awareness:    conn.awareness,
	}, conn.id)
	return nil
}

// handleAwareness records the client's latest awareness payload and
// rebroadcasts it. Awareness is opaque to the server.
func (h *Hub) handleAwareness(room *Room, conn *Conn, msg ClientMessage) {
	if !conn.joined {
		conn.writeError(ErrCodeNotJoined, "send a join frame before awareness")
		return
	}
	room.setAwareness(conn.id, msg.Awareness)
	room.broadcast(ServerMessage{
		Type:         MsgTypeAwareness,
		ConnectionID: conn.id,
		UserID:       conn.user.ID.String(),
		DisplayName:  conn.effectiveDisplayName(),
		Role:         conn.role,
		Awareness:    msg.Awareness,
	}, conn.id)
}

// handleDocUpdate persists the binary CRDT update and fans it out to other
// room members. Viewers are blocked at upgrade so any joined client may
// produce updates; a viewer arriving via a future protocol extension is
// rejected here as defense in depth.
func (h *Hub) handleDocUpdate(ctx context.Context, room *Room, conn *Conn, pageID uuid.UUID, msg ClientMessage) error {
	if !conn.joined {
		conn.writeError(ErrCodeNotJoined, "send a join frame before doc-update")
		return nil
	}
	if conn.role != "owner" && conn.role != "editor" {
		conn.writeError(ErrCodeForbidden, "viewer cannot send document updates")
		return nil
	}
	if msg.Update == "" {
		conn.writeError(ErrCodeInvalidMessage, "doc-update missing update payload")
		return nil
	}
	data, ok := decodeUpdatePayload(msg.Update)
	if !ok {
		conn.writeError(ErrCodeInvalidMessage, "doc-update payload is not valid base64")
		return nil
	}
	if len(msg.PageData) > 0 && !isJSONObject(msg.PageData) {
		conn.writeError(ErrCodeInvalidMessage, "pageData must be a JSON object")
		return nil
	}
	if len(msg.PageData) > 0 && (h.pool == nil || h.pages == nil) {
		conn.writeError(ErrCodeInternal, "snapshot projection is unavailable")
		return nil
	}
	room.historyMu.Lock()
	defer room.historyMu.Unlock()

	var saved repository.CollaborationUpdate
	var err error
	if len(msg.PageData) > 0 {
		err = pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
			var err error
			saved, err = h.repo.AppendUpdate(ctx, tx, pageID, conn.user.ID, CRDTProvider, data)
			if err != nil {
				return err
			}
			_, err = h.pages.ProjectPageSnapshot(ctx, tx, pageID, conn.user.ID, msg.PageData, msg.PreviewHTML)
			return err
		})
	} else {
		saved, err = h.repo.AppendUpdate(ctx, h.pool, pageID, conn.user.ID, CRDTProvider, data)
	}
	if err != nil {
		h.logger.Error("append collaboration update",
			slog.String("page_id", pageID.String()),
			slog.String("connection_id", conn.id),
			slog.Any("error", err))
		conn.writeError(ErrCodeInternal, "failed to persist update")
		// Persistence failure is recoverable — keep the connection so
		// the client can retry. Returning nil keeps the read loop alive.
		return nil
	}
	id := saved.ID
	conn.enqueue(ServerMessage{
		Type:           MsgTypeDocAck,
		UpdateID:       &id,
		ClientUpdateID: msg.ClientUpdateID,
	})
	out := ServerMessage{
		Type:     MsgTypeDocUpdate,
		UserID:   conn.user.ID.String(),
		Update:   msg.Update, // already base64
		UpdateID: &id,
	}
	room.broadcast(out, conn.id)
	return nil
}

func decodeUpdatePayload(encoded string) ([]byte, bool) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	return data, err == nil
}

func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed)
}
