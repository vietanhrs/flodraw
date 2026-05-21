package realtime

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/time/rate"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// defaultReauthInterval is how often the Hub re-checks each live
// connection's team role. If the user has been removed, demoted to viewer,
// or the page has been deleted, the Hub sends MsgTypeKicked and closes
// the connection. The technical design's "kicked" envelope is the
// mechanism that backs this behavior.
const defaultReauthInterval = 60 * time.Second

// AuthorizeFunc resolves a (pageId, userId) pair to the caller's current
// team role on that page. Returns a non-nil error when the page no longer
// exists or the caller is no longer a team member. Used by the periodic
// reauth loop to kick connections after access is revoked.
type AuthorizeFunc func(ctx context.Context, pageID, userID uuid.UUID) (role string, err error)

// collaborationRepository is the subset of repository.PageCollaborationRepo
// the Hub uses. Defined here as an interface so unit tests can inject
// blocking or counting fakes without a real database.
type collaborationRepository interface {
	GetState(context.Context, repository.Querier, uuid.UUID) (repository.CollaborationState, error)
	ListUpdatesAfter(context.Context, repository.Querier, uuid.UUID, int64) ([]repository.CollaborationUpdate, error)
	AppendUpdate(context.Context, repository.Querier, uuid.UUID, uuid.UUID, string, []byte) (repository.CollaborationUpdate, error)
}

// pageProjectionRepository is the subset of repository.PageRepo the Hub
// uses to project the latest CRDT-derived PageData snapshot onto the page
// in the same transaction that persists the doc-update.
type pageProjectionRepository interface {
	ProjectPageSnapshot(context.Context, repository.Querier, uuid.UUID, uuid.UUID, json.RawMessage, *string) (repository.Page, error)
}

// Compile-time checks that the production repos satisfy the interfaces.
var (
	_ collaborationRepository  = (*repository.PageCollaborationRepo)(nil)
	_ pageProjectionRepository = (*repository.PageRepo)(nil)
)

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
	// pool is held as repository.DBExecutor (a Querier that can also
	// Begin) rather than *pgxpool.Pool so unit tests can inject a fake
	// without standing up a real pool. *pgxpool.Pool satisfies the
	// interface, so production wiring is unchanged.
	pool   repository.DBExecutor
	repo   collaborationRepository
	pages  pageProjectionRepository
	logger *slog.Logger

	// authorize, when non-nil, is invoked periodically per connection to
	// re-check the user's team role. If it returns an error or a non-
	// editing role, the Hub sends MsgTypeKicked and closes the conn.
	authorize      AuthorizeFunc
	reauthInterval time.Duration

	// maxConnsPerRoom caps concurrent collaborators per page. 0 = use
	// defaultMaxConnsPerRoom (applied at room creation time).
	maxConnsPerRoom int

	// msgRate / msgBurst configure the per-connection token bucket.
	// 0 = use defaults (defaultMsgRatePerSec / defaultMsgBurst).
	msgRate  rate.Limit
	msgBurst int

	// frameObserver, when non-nil, is notified once per inbound frame.
	// Wired by SetFrameObserver from cmd; nil in tests by default.
	frameObserver FrameObserver

	mu    sync.RWMutex
	rooms map[uuid.UUID]*Room
}

// NewHub builds a Hub with the given persistence layer. authorize may be
// nil to disable periodic re-authorization (useful in tests).
//
// pool is typed as repository.DBExecutor; in production *pgxpool.Pool
// satisfies it, in tests a fake (or nil) is acceptable as long as code
// paths that require Begin are not exercised.
func NewHub(
	pool repository.DBExecutor,
	repo *repository.PageCollaborationRepo,
	pages *repository.PageRepo,
	logger *slog.Logger,
	authorize AuthorizeFunc,
) *Hub {
	return &Hub{
		pool:            pool,
		repo:            repo,
		pages:           pages,
		logger:          logger,
		authorize:       authorize,
		reauthInterval:  defaultReauthInterval,
		maxConnsPerRoom: defaultMaxConnsPerRoom,
		rooms:           make(map[uuid.UUID]*Room),
	}
}

// SetReauthInterval overrides the periodic reauth cadence. Mainly for
// tests that want to observe a kick within a few hundred ms.
func (h *Hub) SetReauthInterval(d time.Duration) { h.reauthInterval = d }

// SetMaxConnsPerRoom overrides the per-page connection cap. Mainly for
// tests that want to exercise the room-full path with a small cap.
func (h *Hub) SetMaxConnsPerRoom(n int) {
	if n > 0 {
		h.maxConnsPerRoom = n
	}
}

// SetMessageRate overrides the per-connection rate limit applied to all
// inbound frames except clean leaves. r is the steady-state rate in
// messages/second; burst is the maximum burst. Mainly for tests that
// want to trip the rate_limited error envelope within a few frames.
func (h *Hub) SetMessageRate(r rate.Limit, burst int) {
	h.msgRate = r
	h.msgBurst = burst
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

// Stats returns a snapshot of (rooms, connections) for the metrics
// exporter. Lock-order: h.mu (read) then r.mu via size(); matches every
// other read path in the hub.
func (h *Hub) Stats() (rooms int, connections int) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	rooms = len(h.rooms)
	for _, r := range h.rooms {
		connections += r.size()
	}
	return rooms, connections
}

// FrameObserver receives one call per inbound websocket frame, tagged
// with the client message type. Implemented by observability.Metrics in
// production; nil-safe so tests can run without metrics.
type FrameObserver interface {
	ObserveFrame(msgType string)
}

// SetFrameObserver wires an observer for inbound frame counts. Called
// once at startup, before Serve is reached; not safe to swap at runtime.
func (h *Hub) SetFrameObserver(o FrameObserver) { h.frameObserver = o }

func (h *Hub) observeFrame(msgType string) {
	if h.frameObserver != nil {
		h.frameObserver.ObserveFrame(msgType)
	}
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
	if h.maxConnsPerRoom > 0 {
		r.maxConns = h.maxConnsPerRoom
	}
	h.rooms[pageID] = r
	return r
}

// Serve attaches an already-accepted websocket to the page's room and runs
// the connection lifecycle until the peer disconnects or ctx is cancelled.
// Serve always closes ws before returning, and waits for the per-conn
// write/reauth goroutines to finish so they don't outlive the request.
func (h *Hub) Serve(ctx context.Context, ws *websocket.Conn, pageID uuid.UUID, user repository.User, role string) {
	conn := newConn(ws, user, role, h.logger)
	// Override the conn's default limiter when the hub was configured
	// with non-default rate/burst (typically by tests).
	if h.msgRate > 0 && h.msgBurst > 0 {
		conn.limiter = rate.NewLimiter(h.msgRate, h.msgBurst)
	}
	room := h.getOrCreateRoom(pageID)

	switch room.add(conn) {
	case addAtCap:
		// Synchronously deliver an error frame before closing. We have
		// not started the write pump yet, so write to the ws directly.
		// The cap check and the insert are atomic in room.add, so a
		// concurrent joiner filling the last slot cannot bypass this
		// branch into the duplicate-id path.
		writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
		_ = writeJSON(writeCtx, ws, ServerMessage{
			Type:    MsgTypeKicked,
			Code:    ErrCodeRoomFull,
			Message: "page room is at capacity",
		})
		cancel()
		_ = ws.Close(websocket.StatusPolicyViolation, "room full")
		return
	case addDuplicate:
		// UUID collision on conn.id — effectively unreachable.
		_ = ws.Close(websocket.StatusInternalError, "duplicate connection id")
		return
	}

	// Bound the read/write loops to the request lifetime.
	loopCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup

	// Order matters on shutdown. Defers run LIFO, so the LAST declared
	// runs FIRST. We want, in order: (1) cancel loopCtx, (2) wait for
	// goroutines to drain, (3) close ws, (4) broadcast leave + remove.
	defer h.handleDisconnect(room, conn)                                       // fires LAST
	defer conn.closeWithReason(websocket.StatusNormalClosure, "session ended") // fires SECOND-LAST
	defer wg.Wait()                                                            // fires SECOND
	defer cancel()                                                             // fires FIRST

	wg.Add(1)
	go func() {
		defer wg.Done()
		conn.runWritePump(loopCtx)
	}()

	if h.authorize != nil && h.reauthInterval > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.runReauthLoop(loopCtx, cancel, conn, pageID)
		}()
	}

	if err := h.runReadLoop(loopCtx, room, conn, pageID); err != nil {
		if !errors.Is(err, errConnClosed) {
			h.logger.Debug("ws read loop exited with error",
				slog.String("connection_id", conn.id),
				slog.String("page_id", pageID.String()),
				slog.Any("error", err))
		}
	}
}

// runReauthLoop polls h.authorize on a fixed cadence. On revocation or
// role change it sends a MsgTypeKicked envelope and cancels loopCtx so
// the read loop exits.
//
// The kicked frame is written SYNCHRONOUSLY (bypassing the write pump's
// queue) because cancelling loopCtx interrupts the read loop's
// ws.Read, and coder/websocket's Read closes the underlying connection
// when its context is cancelled. Writing the kicked frame first
// guarantees the client sees it before the close. ws.Conn is documented
// as safe for concurrent use, so this does not race the write pump.
func (h *Hub) runReauthLoop(ctx context.Context, cancel context.CancelFunc, conn *Conn, pageID uuid.UUID) {
	ticker := time.NewTicker(h.reauthInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			role, err := h.authorize(ctx, pageID, conn.user.ID)
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return
				}
				h.logger.Info("reauth revoked access; kicking",
					slog.String("connection_id", conn.id),
					slog.String("page_id", pageID.String()),
					slog.String("user_id", conn.user.ID.String()),
					slog.Any("error", err))
				h.kickConn(ctx, conn, ErrCodeUnauthorized, "authorization revoked")
				cancel()
				return
			}
			if role != conn.role {
				h.logger.Info("reauth role changed; kicking",
					slog.String("connection_id", conn.id),
					slog.String("page_id", pageID.String()),
					slog.String("user_id", conn.user.ID.String()),
					slog.String("old_role", conn.role),
					slog.String("new_role", role))
				h.kickConn(ctx, conn, ErrCodeRoleChanged, "your team role changed; please reconnect")
				cancel()
				return
			}
		}
	}
}

// kickConn writes a MsgTypeKicked envelope synchronously to the
// connection's underlying websocket. See runReauthLoop's docstring for
// why this bypasses the write pump.
func (h *Hub) kickConn(ctx context.Context, conn *Conn, code, message string) {
	writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	err := writeJSON(writeCtx, conn.ws, ServerMessage{
		Type:    MsgTypeKicked,
		Code:    code,
		Message: message,
	})
	if err != nil && !isExpectedCloseError(err) {
		h.logger.Debug("ws kick write failed",
			slog.String("connection_id", conn.id),
			slog.Any("error", err))
	}
}

// runReadLoop dispatches incoming frames by message type. The first frame
// must be MsgTypeJoin; later frames operate on the joined connection. The
// loop returns when the peer closes, ctx is cancelled, or an unrecoverable
// error occurs.
//
// Rate limiting is applied at the top of the loop so EVERY incoming frame
// — valid, unknown-type, or malformed — consumes a token. Without this,
// an attacker could spam join/unknown/malformed messages and never trip
// the limiter that only the awareness/doc-update handlers used to check.
// MsgTypeLeave is excluded because it is the terminal frame and the loop
// exits immediately; throttling it adds no benefit.
func (h *Hub) runReadLoop(ctx context.Context, room *Room, conn *Conn, pageID uuid.UUID) error {
	for {
		msg, frameErr := conn.readNext(ctx)

		// Fatal read errors (ctx cancel, network close) exit the loop.
		// errInvalidFrame is recoverable — handled after the rate-limit
		// check below.
		if frameErr != nil && !errors.Is(frameErr, errInvalidFrame) {
			return frameErr
		}

		// Observe the frame BEFORE the rate limiter so the metric
		// counts every frame the hub actually parses, including ones
		// the limiter subsequently drops. Without this, a flooding
		// client looks idle in /metrics while the server is burning
		// CPU on rate_limited error envelopes.
		h.observeFrame(frameTypeLabel(msg, frameErr))

		// Skip rate limiting for clean Leave — it ends the session.
		if frameErr != nil || msg.Type != MsgTypeLeave {
			if conn.limiter != nil && !conn.limiter.Allow() {
				conn.writeError(ErrCodeRateLimited, "message rate exceeded")
				continue
			}
		}

		if frameErr != nil {
			// errInvalidFrame: malformed JSON or non-text frame.
			conn.writeError(ErrCodeInvalidMessage, "frame could not be decoded as a client message")
			continue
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

// frameTypeLabel returns the value used for the "type" label on the
// flodraw_realtime_frames_total counter. "invalid" covers malformed JSON
// and binary frames (errInvalidFrame); "unknown" covers parseable frames
// whose Type field is empty or not in the known set.
func frameTypeLabel(msg ClientMessage, frameErr error) string {
	if frameErr != nil {
		return "invalid"
	}
	switch msg.Type {
	case MsgTypeJoin, MsgTypeAwareness, MsgTypeDocUpdate, MsgTypeLeave:
		return msg.Type
	default:
		return "unknown"
	}
}

// handleJoin completes the join handshake. Holds room.historyMu for the
// entire snapshot + replay + markJoined sequence so concurrent doc-updates
// from peers cannot persist or broadcast between our SELECT and our
// markJoined — that would leave the joiner missing live updates.
//
// Ordering inside the lock:
//  1. Stash client-supplied metadata on the connection.
//  2. Enqueue the joined envelope, the replay of persisted updates, and
//     the presence-list — all while conn.joined is still false, so other
//     connections (which would have to wait on historyMu anyway) won't
//     include us in any concurrent broadcast.
//  3. Mark conn.joined.
//  4. Broadcast our presence to other peers (an awareness frame).
//
// Any DB failure during the snapshot/replay enqueue logs at Error and
// closes this connection; we return nil so the read loop's caller (Serve)
// does not log the same incident a second time at Debug.
func (h *Hub) handleJoin(ctx context.Context, room *Room, conn *Conn, pageID uuid.UUID, msg ClientMessage) error {
	if room.isJoined(conn.id) {
		conn.writeError(ErrCodeAlreadyJoined, "join already accepted on this connection")
		return nil
	}

	room.historyMu.Lock()
	defer room.historyMu.Unlock()

	room.setClientMetadata(conn.id, msg.DisplayName, msg.Color)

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
		conn.closeWithReason(websocket.StatusInternalError, "load state failed")
		return nil
	}
	conn.enqueue(joined)

	updates, err := h.repo.ListUpdatesAfter(ctx, h.pool, pageID, minID)
	if err != nil {
		h.logger.Error("list collaboration updates",
			slog.String("page_id", pageID.String()),
			slog.Any("error", err))
		conn.writeError(ErrCodeInternal, "failed to load collaboration history")
		conn.closeWithReason(websocket.StatusInternalError, "load history failed")
		return nil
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

	// Mark joined: from now on we accept incoming awareness/doc-update
	// and other connections' broadcasts include us.
	if !room.markJoined(conn.id) {
		// Defensive: connection disappeared from the room during join
		// (e.g., evicted by slow-consumer logic). Nothing more to do.
		return nil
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
	}, conn.id)
	return nil
}

// handleAwareness records the client's latest awareness payload and
// rebroadcasts it. Awareness is opaque to the server.
//
// Rate limiting is applied in runReadLoop before dispatch.
func (h *Hub) handleAwareness(room *Room, conn *Conn, msg ClientMessage) {
	if !room.isJoined(conn.id) {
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
// room members. When the client also supplies a PageData snapshot, the
// persist and snapshot projection happen in one transaction so the page
// row never diverges from the update log. Viewers are blocked at upgrade
// so any joined client may produce updates; a viewer arriving via a
// future protocol extension is rejected here as defense in depth.
//
// Takes room.historyMu — see handleJoin for the atomicity reasoning.
//
// Rate limiting is applied in runReadLoop before dispatch.
//
// The persist inherits the connection's context: if the client disconnects
// mid-INSERT, the row is lost. Acceptable because Yjs CRDT updates are
// idempotent and the client will resend on reconnect. If at-most-once-per-
// frame durability is ever needed, switch to context.WithoutCancel(ctx) +
// a short WithTimeout.
func (h *Hub) handleDocUpdate(ctx context.Context, room *Room, conn *Conn, pageID uuid.UUID, msg ClientMessage) error {
	if !room.isJoined(conn.id) {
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
			var innerErr error
			saved, innerErr = h.repo.AppendUpdate(ctx, tx, pageID, conn.user.ID, CRDTProvider, data)
			if innerErr != nil {
				return innerErr
			}
			_, innerErr = h.pages.ProjectPageSnapshot(ctx, tx, pageID, conn.user.ID, msg.PageData, msg.PreviewHTML)
			return innerErr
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

// handleDisconnect removes a connection from the room and broadcasts a
// null-awareness frame to remaining peers so their UIs can drop the
// cursor/selection markers for the departed user. The leave broadcast
// fires only if the connection had completed its join — no point telling
// peers about a presence they never saw.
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

func decodeUpdatePayload(encoded string) ([]byte, bool) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	return data, err == nil
}

func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed)
}
