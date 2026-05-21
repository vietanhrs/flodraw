package realtime

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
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
	ListUpdatesAfter(ctx context.Context, q repository.Querier, pageID uuid.UUID, minID int64, limit int) ([]repository.CollaborationUpdate, error)
	AppendUpdate(context.Context, repository.Querier, uuid.UUID, uuid.UUID, string, []byte) (repository.CollaborationUpdate, error)
}

// collaborationReplayBatchSize bounds the per-call result set for the
// update log on join replay. The full replay loops in batches; a flood
// of updates between snapshots cannot blow up the heap on one trip
// because each round-trip is capped at this many rows.
const collaborationReplayBatchSize = 1000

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
	// Stored as atomic.Pointer so observeFrame can read it lock-free
	// on every frame and SetFrameObserver can safely run after the
	// hub has started serving requests (e.g. a future hot-swap of the
	// metrics backend).
	frameObserver atomic.Pointer[frameObserverHolder]

	mu    sync.RWMutex
	rooms map[uuid.UUID]*Room
}

// frameObserverHolder boxes the interface value so atomic.Pointer (which
// stores *T) can hold an arbitrary FrameObserver implementation. Storing
// the interface directly via atomic.Value would panic if SetFrameObserver
// were ever called with a different concrete type; the holder pattern
// sidesteps that.
type frameObserverHolder struct {
	o FrameObserver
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

// SetReauthInterval overrides the periodic reauth cadence.
//
// NOT runtime-safe: read in runReauthLoop without synchronisation, so
// this MUST be called before Serve is reached for any connection. The
// happens-before edge from goroutine start covers single-shot startup
// configuration; concurrent mutation during serving would race.
// Intended for tests that want to observe a kick within a few hundred ms.
func (h *Hub) SetReauthInterval(d time.Duration) { h.reauthInterval = d }

// SetMaxConnsPerRoom overrides the per-page connection cap.
//
// NOT runtime-safe: read in joinOrCreateRoom without synchronisation.
// Same startup-only contract as SetReauthInterval. Mainly for tests
// that want to exercise the room-full path with a small cap.
func (h *Hub) SetMaxConnsPerRoom(n int) {
	if n > 0 {
		h.maxConnsPerRoom = n
	}
}

// SetMessageRate overrides the per-connection rate limit applied to all
// inbound frames except clean leaves. r is the steady-state rate in
// messages/second; burst is the maximum burst.
//
// NOT runtime-safe: read in Serve without synchronisation. Same
// startup-only contract as SetReauthInterval. Mainly for tests that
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

// FrameObserver is the realtime hub's metrics sink. ObserveFrame is
// called once per inbound websocket frame (tagged with the message
// type); ObserveAbandonedWrite is called when a doc-update persist
// fails because the underlying connection context was cancelled — Yjs
// idempotency lets the client retry on reconnect, but the write itself
// was lost. The metric lets ops see how often that path fires; a slow
// climb is fine, a steady ramp suggests the protocol assumption that
// "retries fill the gap" is being violated.
//
// Implemented by observability.Metrics in production; nil-safe so tests
// can run without metrics.
type FrameObserver interface {
	ObserveFrame(msgType string)
	ObserveAbandonedWrite()
}

// SetFrameObserver wires an observer for inbound frame counts. Safe to
// call before or after Serve has begun: the observer is stored via
// atomic.Pointer so observeFrame's per-frame read is lock-free and any
// concurrent SetFrameObserver call publishes atomically. Passing nil
// disables observation.
func (h *Hub) SetFrameObserver(o FrameObserver) {
	if o == nil {
		h.frameObserver.Store(nil)
		return
	}
	h.frameObserver.Store(&frameObserverHolder{o: o})
}

func (h *Hub) observeFrame(msgType string) {
	holder := h.frameObserver.Load()
	if holder == nil || holder.o == nil {
		return
	}
	holder.o.ObserveFrame(msgType)
}

// observeAbandonedWrite increments the abandoned-write counter when a
// doc-update persist fails because ctx was cancelled (the client
// disconnected mid-INSERT). Nil-safe.
func (h *Hub) observeAbandonedWrite() {
	holder := h.frameObserver.Load()
	if holder == nil || holder.o == nil {
		return
	}
	holder.o.ObserveAbandonedWrite()
}

// defaultIdleRoomSweepInterval is the cadence at which Run sweeps the
// rooms map for entries that hold a zero-conn Room but were not deleted
// by the onEmpty callback. In normal operation the callback handles it;
// the sweep is a defensive belt-and-braces for missed cleanups (e.g. a
// panic in handleDisconnect before remove fires).
const defaultIdleRoomSweepInterval = 30 * time.Second

// Run blocks until ctx is cancelled, running periodic housekeeping on
// the hub. Today that means sweeping idle rooms — entries in h.rooms
// whose underlying Room has zero connections — which guards against the
// rooms map growing unbounded if a future code change ever fails to
// fire onEmpty. Safe to call without Run too: every Hub method works
// standalone; Run just provides the defensive sweep.
//
// Intended call site: cmd/backend serves the HTTP listener and Run in
// parallel via the same parent ctx, so both terminate on SIGTERM.
func (h *Hub) Run(ctx context.Context) {
	h.runWithSweepInterval(ctx, defaultIdleRoomSweepInterval)
}

// runWithSweepInterval is the test seam for Run.
func (h *Hub) runWithSweepInterval(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		<-ctx.Done()
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.sweepIdleRooms()
		}
	}
}

// sweepIdleRooms drops rooms whose underlying Room has zero
// connections. Exposed for tests via a separate method so they can
// trigger one sweep without spinning up the ticker goroutine.
func (h *Hub) sweepIdleRooms() {
	h.mu.Lock()
	for pageID, room := range h.rooms {
		// size() takes room.mu — fine to call under h.mu because the
		// lock order h.mu → room.mu is the same as every other hub
		// read path.
		if room.size() == 0 {
			delete(h.rooms, pageID)
		}
	}
	h.mu.Unlock()
}

// joinOrCreateRoom attaches conn to the room for pageID, creating the
// room lazily if needed. Returns the room (nil iff outcome != addOK)
// and the addOutcome for the caller to render an error envelope.
//
// Atomicity matters here on BOTH branches:
//
//   - Create branch: between publishing a fresh room into h.rooms and
//     running its first room.add(conn), the room briefly sits in the
//     registry with size() == 0. The idle-room sweeper and the
//     onEmpty callback both treat size() == 0 as "drop this room"; a
//     sweep tick interleaved between publish and add would unregister
//     a room that already had a connection on the way in. The next
//     client for the same page would create a fresh room and split
//     presence.
//
//   - Existing branch: between releasing h.mu after looking up the
//     room and running room.add(conn), the LAST remaining conn could
//     remove itself; that fires onEmpty, which then takes h.mu and
//     deletes the entry from h.rooms because size() == 0 still holds
//     (the joiner has not added yet). The joiner's room.add then
//     succeeds on an orphan Room that nobody else can find — same
//     split-presence bug as the create branch.
//
// Fix: hold h.mu for the WHOLE flow, including room.add. Under this
// invariant:
//
//   - Other goroutines (sweep, IsRoomActive, Stats, onEmpty, future
//     joiners) can only observe the room once it already has
//     size() >= 1 after our add.
//   - onEmpty's recheck (`if room.size() == 0`) is correct even
//     against this path because by the time onEmpty gets h.mu, we have
//     already incremented size.
//   - Lock order h.mu → r.mu (from r.add taking r.mu inside) matches
//     every other path (sweep, IsRoomActive, Stats), so no deadlock.
//
// The pre-add for a brand-new room is uncontested (no other goroutine
// holds a pointer yet) and is guaranteed addOK in steady state; we
// still check defensively in case a future Room invariant changes.
func (h *Hub) joinOrCreateRoom(pageID uuid.UUID, conn *Conn) (*Room, addOutcome) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if r, ok := h.rooms[pageID]; ok {
		return r, r.add(conn)
	}

	r := newRoom(pageID, func() {
		h.mu.Lock()
		// Only drop the room if it is still empty under the write lock
		// — between the unlock in Room.remove and re-acquiring here, a
		// new joiner could have arrived (and now will arrive only
		// AFTER this defer-driven path releases h.mu, because the
		// joiner contends on the same h.mu).
		if room, ok := h.rooms[pageID]; ok && room.size() == 0 {
			delete(h.rooms, pageID)
		}
		h.mu.Unlock()
	})
	if h.maxConnsPerRoom > 0 {
		r.maxConns = h.maxConnsPerRoom
	}
	outcome := r.add(conn)
	if outcome != addOK {
		// Unreachable for a fresh room. Don't publish a half-baked
		// entry; surface the outcome so Serve can close cleanly.
		return nil, outcome
	}
	h.rooms[pageID] = r
	return r, addOK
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
	room, outcome := h.joinOrCreateRoom(pageID, conn)
	switch outcome {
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

// handleJoin completes the join handshake in two phases:
//
//   Phase A (no lock): GetState plus the bulk of ListUpdatesAfter
//                      pagination runs WITHOUT historyMu, so concurrent
//                      doc-update broadcasts to other peers can proceed
//                      while a slow joiner is loading history.
//   Phase B (lock):    re-acquire historyMu, drain any updates that
//                      arrived after Phase A's last read, then enqueue
//                      the presence-list, markJoined, and broadcast our
//                      arrival. The lock window is small — just one
//                      catch-up SELECT plus the bookkeeping.
//
// Correctness invariant: every update with id > snapshot.stateVersion
// must reach the joiner's sendCh exactly once and in id-ascending order.
//   - Phase A enqueues every update up to some watermark headSeen.
//   - Phase B holds historyMu, blocking handleDocUpdate, then SELECTs
//     ids > headSeen and enqueues them. Any update appended after the
//     lock is held arrives via room.broadcast AFTER markJoined.
//   - Same goroutine enqueues both phases, so FIFO order in sendCh is
//     guaranteed by the channel.
//
// Any DB failure during the snapshot/replay enqueue logs at Error and
// closes this connection; we return nil so the read loop's caller
// (Serve) does not log the same incident a second time at Debug.
func (h *Hub) handleJoin(ctx context.Context, room *Room, conn *Conn, pageID uuid.UUID, msg ClientMessage) error {
	if room.isJoined(conn.id) {
		conn.writeError(ErrCodeAlreadyJoined, "join already accepted on this connection")
		return nil
	}

	// --- Phase A: no lock. ---
	// Pull the latest compacted state row (if any) plus updates beyond
	// its state_version. The client merges them via the CRDT library.
	state, stateErr := h.repo.GetState(ctx, h.pool, pageID)
	var minID int64
	joined := ServerMessage{
		Type:         MsgTypeJoined,
		ConnectionID: conn.id,
		UserID:       conn.user.ID.String(),
		DisplayName:  fallbackDisplayName(msg.DisplayName, conn.user.DisplayName),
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

	headSeen, err := h.replayUpdates(ctx, conn, pageID, minID)
	if err != nil {
		h.logger.Error("list collaboration updates (phase A)",
			slog.String("page_id", pageID.String()),
			slog.Any("error", err))
		conn.writeError(ErrCodeInternal, "failed to load collaboration history")
		conn.closeWithReason(websocket.StatusInternalError, "load history failed")
		return nil
	}

	// --- Phase B: historyMu held. ---
	room.historyMu.Lock()
	defer room.historyMu.Unlock()

	// Stash client-supplied metadata under the lock so concurrent
	// broadcasts/presence iterations see consistent fields.
	room.setClientMetadata(conn.id, msg.DisplayName, msg.Color)

	// Catch up on anything that appended while Phase A was running.
	// We hold historyMu, so handleDocUpdate is blocked from here until
	// after we markJoined and release the lock.
	if _, err := h.replayUpdates(ctx, conn, pageID, headSeen); err != nil {
		h.logger.Error("list collaboration updates (phase B catch-up)",
			slog.String("page_id", pageID.String()),
			slog.Any("error", err))
		conn.writeError(ErrCodeInternal, "failed to load collaboration history")
		conn.closeWithReason(websocket.StatusInternalError, "load history failed")
		return nil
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
	// updates from a single message type. Pull the effective name from
	// the room (under RLock) instead of from a *Conn field, since the
	// per-conn presence state now lives in Room.state.
	room.broadcast(ServerMessage{
		Type:         MsgTypeAwareness,
		ConnectionID: conn.id,
		UserID:       conn.user.ID.String(),
		DisplayName:  room.snapshotDisplayName(conn),
		Role:         conn.role,
	}, conn.id)
	return nil
}

// replayUpdates pages through page_collaboration_updates with id > minID,
// enqueueing each row as a MsgTypeDocUpdate frame on conn. Returns the
// highest id observed (or minID if nothing matched), which the caller
// uses as the watermark for the next replay phase. Stops when a batch
// returns fewer rows than the configured page size.
func (h *Hub) replayUpdates(ctx context.Context, conn *Conn, pageID uuid.UUID, minID int64) (int64, error) {
	headSeen := minID
	for {
		batch, err := h.repo.ListUpdatesAfter(ctx, h.pool, pageID, headSeen, collaborationReplayBatchSize)
		if err != nil {
			return headSeen, err
		}
		if len(batch) == 0 {
			return headSeen, nil
		}
		for _, u := range batch {
			id := u.ID
			conn.enqueue(ServerMessage{
				Type:     MsgTypeDocUpdate,
				UserID:   u.UserID.String(),
				Update:   base64.StdEncoding.EncodeToString(u.UpdateData),
				UpdateID: &id,
			})
		}
		headSeen = batch[len(batch)-1].ID
		if len(batch) < collaborationReplayBatchSize {
			return headSeen, nil
		}
	}
}

// fallbackDisplayName picks the client-supplied display name when it is
// non-empty, otherwise the user's canonical name. Used to build the
// joined envelope before setClientMetadata has stamped the conn fields
// (the joined envelope is enqueued in Phase A, outside the room lock).
func fallbackDisplayName(client, canonical string) string {
	if client != "" {
		return client
	}
	return canonical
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
		DisplayName:  room.snapshotDisplayName(conn),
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
		// A ctx-cancelled persist is the C6 "abandoned write" case
		// the audit called out: the client disconnected mid-INSERT
		// so the row never landed, and Yjs idempotency relies on the
		// client retrying on reconnect. Count it so ops can spot a
		// steady ramp (which would mean the protocol assumption is
		// being violated). Other errors are still logged at Error
		// and surfaced to the client as ErrCodeInternal.
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			h.observeAbandonedWrite()
			h.logger.Debug("collaboration update abandoned mid-persist",
				slog.String("page_id", pageID.String()),
				slog.String("connection_id", conn.id),
				slog.Any("error", err))
		} else {
			h.logger.Error("append collaboration update",
				slog.String("page_id", pageID.String()),
				slog.String("connection_id", conn.id),
				slog.Any("error", err))
		}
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
	out := room.remove(conn)
	if !out.removed || !out.wasJoined {
		return
	}
	room.broadcast(ServerMessage{
		Type:         MsgTypeAwareness,
		ConnectionID: conn.id,
		UserID:       conn.user.ID.String(),
		DisplayName:  out.displayName,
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
