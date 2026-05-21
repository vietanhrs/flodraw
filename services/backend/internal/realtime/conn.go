package realtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// sendBufferSize bounds queued server frames per connection. A slow reader
// that fills it gets disconnected so other room members are not blocked.
const sendBufferSize = 64

// writeTimeout caps how long a single WriteMessage may take. Connections
// that block longer are considered unhealthy and closed.
const writeTimeout = 10 * time.Second

// defaultMsgRatePerSec and defaultMsgBurst bound the in-bound rate of
// awareness + doc-update frames per connection. The technical design
// requires WebSocket message-throughput rate limits; thresholds are
// implementation configuration, not part of the API contract.
const (
	defaultMsgRatePerSec = 30
	defaultMsgBurst      = 60
)

// Conn is a single client websocket attached to a Room. It owns the read
// loop on the caller goroutine and a write goroutine that drains sendCh.
//
// Field synchronization:
//   - id, user, role, ws, logger, sendCh, closeOnce, closed, limiter are
//     immutable or self-synchronizing after newConn.
//   - joined, displayName, color, awareness are mutable; all access (read
//     and write) MUST be protected by the owning Room's mu, with one
//     exception: writes by the connection's own read goroutine in
//     handleJoin/handleAwareness happen under Room.mu via the
//     Room.markJoined / Room.setClientMetadata / Room.setAwareness
//     helpers; the same goroutine may then read those fields without
//     re-locking (no race with itself).
type Conn struct {
	id   string
	user repository.User
	role string

	// joined is set after MsgTypeJoin catch-up frames have been enqueued.
	// doc-update and awareness messages received before then are rejected.
	joined      bool
	displayName string
	color       string
	awareness   json.RawMessage

	ws     *websocket.Conn
	logger *slog.Logger

	sendCh chan ServerMessage

	limiter *rate.Limiter

	// readBuf is reused across every readNext call on this connection
	// so a steady flood of doc-update frames does not allocate a fresh
	// []byte for each frame body. Owned by the read goroutine only; no
	// locking required.
	readBuf bytes.Buffer

	closeOnce sync.Once
	closed    chan struct{}
}

// newConn builds a Conn around an accepted websocket.
//
// Contract: production callers (Hub.Upgrade) MUST pass a non-nil ws and
// logger; websocket.Accept guarantees the ws and the Hub holds a logger
// by construction. Unit tests in this package may pass a nil ws to poke
// internal handler functions directly, provided they never trigger
// ws.Read/Write/Close on the resulting *Conn.
func newConn(ws *websocket.Conn, user repository.User, role string, logger *slog.Logger) *Conn {
	return &Conn{
		id:      uuid.NewString(),
		user:    user,
		role:    role,
		ws:      ws,
		logger:  logger,
		sendCh:  make(chan ServerMessage, sendBufferSize),
		limiter: rate.NewLimiter(rate.Limit(defaultMsgRatePerSec), defaultMsgBurst),
		closed:  make(chan struct{}),
	}
}

// ID returns the connection id assigned by the server.
func (c *Conn) ID() string { return c.id }

// UserID returns the authenticated user's id.
func (c *Conn) UserID() uuid.UUID { return c.user.ID }

// Role returns the team role (owner|editor). Viewers cannot collaborate, so
// they never reach this type.
func (c *Conn) Role() string { return c.role }

// Presence projects this connection into a Presence row for broadcast.
//
// Reads c.displayName / c.color / c.awareness — callers MUST hold the
// owning Room's mu, OR be the connection's own read goroutine reading
// fields that goroutine itself wrote.
func (c *Conn) Presence() Presence {
	return Presence{
		ConnectionID: c.id,
		UserID:       c.user.ID.String(),
		DisplayName:  c.effectiveDisplayName(),
		Color:        c.color,
		Role:         c.role,
		Awareness:    c.awareness,
	}
}

// effectiveDisplayName returns the client-supplied displayName when set,
// otherwise the canonical name from the user's account.
//
// Trust note: c.displayName is client-supplied during MsgTypeJoin and is
// NOT validated for impersonation. The server forwards it as part of the
// presence frame alongside c.user.ID (server-authoritative). Receiving
// clients MUST render the (userId, displayName) pair together; the userId
// is the source of truth for identity.
//
// Same locking contract as Presence.
func (c *Conn) effectiveDisplayName() string {
	if c.displayName != "" {
		return c.displayName
	}
	return c.user.DisplayName
}

// enqueue sends msg to this connection's write loop. If the buffer is full
// the connection is closed with a server-busy status; this prevents one
// slow reader from blocking room broadcasts.
func (c *Conn) enqueue(msg ServerMessage) {
	select {
	case c.sendCh <- msg:
	case <-c.closed:
	default:
		// Slow reader — disconnect so room-wide broadcasts keep flowing.
		c.closeWithReason(websocket.StatusPolicyViolation, "send buffer overflow")
	}
}

// writeError sends a typed error envelope. Best effort — if the channel is
// closed/full the error is logged and dropped.
func (c *Conn) writeError(code, msg string) {
	c.enqueue(ServerMessage{Type: MsgTypeError, Code: code, Message: msg})
}

// closeWithReason closes the websocket once, signalling write/read loops
// to exit. Subsequent calls are no-ops.
func (c *Conn) closeWithReason(code websocket.StatusCode, reason string) {
	c.closeOnce.Do(func() {
		close(c.closed)
		_ = c.ws.Close(code, reason)
	})
}

// shutdownDrainGrace bounds how long the write pump tries to flush
// queued frames after the connection's context is cancelled. Picked so
// the in-flight kicked envelope from reauth (one small JSON write)
// reliably reaches the client before the socket closes.
const shutdownDrainGrace = 200 * time.Millisecond

// runWritePump drains sendCh and writes JSON frames to the websocket. It
// exits when the channel is closed or the connection is torn down.
//
// On ctx.Done it does NOT exit immediately — it spends up to
// shutdownDrainGrace flushing whatever is already in sendCh. This is the
// mechanism that delivers the MsgTypeKicked frame: the reauth goroutine
// enqueues the kick and then cancels loopCtx, and without a grace window
// Go's select-on-multiple-ready cases could pick <-ctx.Done() before the
// queued kicked frame is written.
func (c *Conn) runWritePump(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			c.drainWithGrace(shutdownDrainGrace)
			return
		case <-c.closed:
			return
		case msg, ok := <-c.sendCh:
			if !ok {
				return
			}
			writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := writeJSON(writeCtx, c.ws, msg)
			cancel()
			if err != nil {
				if !isExpectedCloseError(err) {
					c.logger.Debug("ws write failed", slog.String("connection_id", c.id), slog.Any("error", err))
				}
				c.closeWithReason(websocket.StatusInternalError, "write error")
				return
			}
		}
	}
}

// drainWithGrace writes any frames currently sitting in sendCh, bounded
// by the given duration. Used during pump shutdown so already-queued
// kicked/error envelopes still reach the client.
//
// The grace is a HARD upper bound on the total time spent here, including
// time spent blocked inside ws.Write. A single deadline context covers
// both the channel-receive select AND every write, so a slow client
// cannot stretch wg.Wait() past `grace` by stalling one frame's write
// for writeTimeout. If grace expires mid-write, ws.Write returns
// DeadlineExceeded and we return.
func (c *Conn) drainWithGrace(grace time.Duration) {
	drainCtx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	for {
		select {
		case <-drainCtx.Done():
			return
		case <-c.closed:
			return
		case msg, ok := <-c.sendCh:
			if !ok {
				return
			}
			if err := writeJSON(drainCtx, c.ws, msg); err != nil {
				return
			}
		}
	}
}

// readNext blocks until the next text frame is received and decoded. It
// returns io.EOF-style errors as errConnClosed so the caller can stop.
//
// The frame body is streamed through c.readBuf, a per-connection buffer
// reused across calls, so a long-lived edit session does not allocate a
// fresh []byte for every doc-update. The buffer caps at the websocket
// read limit (handler.go: maxInboundFrameBytes), bounding per-connection
// memory.
func (c *Conn) readNext(ctx context.Context) (ClientMessage, error) {
	mt, r, err := c.ws.Reader(ctx)
	if err != nil {
		if isExpectedCloseError(err) {
			return ClientMessage{}, errConnClosed
		}
		return ClientMessage{}, err
	}
	if mt != websocket.MessageText {
		// Drain the frame so the connection state machine stays
		// consistent before reporting it as invalid.
		_, _ = io.Copy(io.Discard, r)
		return ClientMessage{}, errInvalidFrame
	}

	c.readBuf.Reset()
	if _, err := c.readBuf.ReadFrom(r); err != nil {
		if isExpectedCloseError(err) {
			return ClientMessage{}, errConnClosed
		}
		return ClientMessage{}, err
	}

	var msg ClientMessage
	if err := json.Unmarshal(c.readBuf.Bytes(), &msg); err != nil {
		return ClientMessage{}, errInvalidFrame
	}
	return msg, nil
}

// errConnClosed is returned by readNext when the peer has gone away
// normally (close frame, network shutdown, context cancelled).
var errConnClosed = errors.New("connection closed")

// errInvalidFrame is returned when a frame is binary, malformed JSON, or
// otherwise unparseable. The read loop maps it to a protocol error.
var errInvalidFrame = errors.New("invalid frame")

func writeJSON(ctx context.Context, ws *websocket.Conn, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return ws.Write(ctx, websocket.MessageText, raw)
}

// isExpectedCloseError reports whether err corresponds to a normal close,
// going-away, or context cancellation that should not be logged as an error.
func isExpectedCloseError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	status := websocket.CloseStatus(err)
	switch status {
	case websocket.StatusNormalClosure,
		websocket.StatusGoingAway,
		websocket.StatusNoStatusRcvd,
		websocket.StatusAbnormalClosure:
		return true
	}
	return false
}
