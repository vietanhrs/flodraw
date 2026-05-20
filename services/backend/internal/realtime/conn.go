package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// sendBufferSize bounds queued server frames per connection. A slow reader
// that fills it gets disconnected so other room members are not blocked.
const sendBufferSize = 64

// writeTimeout caps how long a single WriteMessage may take. Connections
// that block longer are considered unhealthy and closed.
const writeTimeout = 10 * time.Second

// Conn is a single client websocket attached to a Room. It owns the read
// loop on the caller goroutine and a write goroutine that drains sendCh.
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

	closeOnce sync.Once
	closed    chan struct{}
}

// newConn builds a Conn around an accepted websocket.
func newConn(ws *websocket.Conn, user repository.User, role string, logger *slog.Logger) *Conn {
	return &Conn{
		id:     uuid.NewString(),
		user:   user,
		role:   role,
		ws:     ws,
		logger: logger,
		sendCh: make(chan ServerMessage, sendBufferSize),
		closed: make(chan struct{}),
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

// runWritePump drains sendCh and writes JSON frames to the websocket. It
// exits when the channel is closed or the connection is torn down.
func (c *Conn) runWritePump(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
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

// readNext blocks until the next text frame is received and decoded. It
// returns io.EOF-style errors as ErrConnClosed so the caller can stop.
func (c *Conn) readNext(ctx context.Context) (ClientMessage, error) {
	mt, data, err := c.ws.Read(ctx)
	if err != nil {
		if isExpectedCloseError(err) {
			return ClientMessage{}, errConnClosed
		}
		return ClientMessage{}, err
	}
	if mt != websocket.MessageText {
		return ClientMessage{}, errInvalidFrame
	}
	var msg ClientMessage
	if err := json.Unmarshal(data, &msg); err != nil {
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
