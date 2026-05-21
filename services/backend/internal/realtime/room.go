package realtime

import (
	"encoding/json"
	"sync"

	"github.com/google/uuid"
)

// defaultMaxConnsPerRoom caps concurrent collaborators on a single page.
// The technical design requires per-page WebSocket connection limits.
const defaultMaxConnsPerRoom = 16

// connState holds the per-connection mutable presence fields that used
// to live on *Conn. They are bundled here so the only way to read or
// mutate them is through Room methods that hold the right lock — there
// is no exported accessor and no longer a *Conn field that a future
// method could touch lock-free.
//
// All fields are guarded by Room.mu: writes hold Lock; reads hold RLock.
type connState struct {
	// joined is set after MsgTypeJoin catch-up frames have been
	// enqueued. doc-update and awareness messages received before that
	// are rejected with ErrCodeNotJoined.
	joined bool
	// displayName is client-supplied during MsgTypeJoin and is NOT
	// validated for impersonation. The server forwards it as part of
	// presence frames alongside the server-authoritative user id.
	displayName string
	color       string
	// awareness is opaque JSON forwarded verbatim. The server never
	// inspects it.
	awareness json.RawMessage
}

// Room is the in-memory presence + broadcast surface for one page id. The
// authoritative document state lives in PostgreSQL; the room only carries
// live connections and the live presence list, per
// docs/technical-design.md "Realtime Collaboration Design".
//
// Locking model:
//   - mu is a sync.RWMutex. It protects the conn-set (this.conns), the
//     parallel state map (this.state), and every field within connState.
//     Read paths (size, isJoined, presences, broadcast, snapshotPresence)
//     take RLock; mutators (add, remove, markJoined, setClientMetadata,
//     setAwareness) take Lock. Read-heavy paths (broadcast under load)
//     no longer serialize behind every writer; the per-room blast radius
//     of a hot writer shrinks accordingly.
//   - historyMu serializes join replay with persisted doc-update append
//     and broadcast, so a catch-up client cannot miss or duplicate live
//     updates. handleDocUpdate holds it for the persist + broadcast
//     sequence; handleJoin holds it only for the phase-B catch-up SELECT
//     plus presence-list + markJoined.
type Room struct {
	pageID   uuid.UUID
	maxConns int

	mu        sync.RWMutex
	historyMu sync.Mutex
	conns     map[string]*Conn
	state     map[string]*connState

	// onEmpty is invoked when the last connection leaves so the hub can
	// drop the room from its registry. Set by the hub at room creation.
	onEmpty func()
}

func newRoom(pageID uuid.UUID, onEmpty func()) *Room {
	return &Room{
		pageID:   pageID,
		maxConns: defaultMaxConnsPerRoom,
		conns:    make(map[string]*Conn),
		state:    make(map[string]*connState),
		onEmpty:  onEmpty,
	}
}

// PageID returns the page this room serves.
func (r *Room) PageID() uuid.UUID { return r.pageID }

// addOutcome distinguishes Room.add failure modes so callers can render
// a stable error envelope (room_full vs internal_error). Returning a
// single bool conflates the capacity path with the duplicate-id path,
// and a separate atCapacity-then-add pair would not be atomic — a peer
// could fill the room between the check and the insert.
type addOutcome int

const (
	addOK addOutcome = iota
	addAtCap
	addDuplicate
)

// add registers a connection atomically. Capacity and duplicate-id are
// both decided under the same lock; the room cannot grow past maxConns
// even under concurrent joins.
func (r *Room) add(c *Conn) addOutcome {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.conns) >= r.maxConns {
		return addAtCap
	}
	if _, exists := r.conns[c.id]; exists {
		return addDuplicate
	}
	r.conns[c.id] = c
	r.state[c.id] = &connState{}
	return addOK
}

// removeOutcome bundles what the disconnect path needs from a removal:
// did we actually remove a conn, had it joined, and what was its last
// effective display name (so the leave broadcast can identify the user
// the same way other peers saw them).
type removeOutcome struct {
	removed     bool
	wasJoined   bool
	displayName string
}

// remove unregisters a connection and fires onEmpty when the room empties.
// Safe to call multiple times for the same connection. The return value
// snapshots the per-conn state under the same lock that deletes it, so
// the leave broadcast can publish the user's last display name without
// re-acquiring the lock on the now-deleted entry.
func (r *Room) remove(c *Conn) removeOutcome {
	var out removeOutcome
	r.mu.Lock()
	if _, ok := r.conns[c.id]; ok {
		out.removed = true
		if s, ok := r.state[c.id]; ok {
			out.wasJoined = s.joined
			out.displayName = effectiveDisplayName(c, s)
		}
		delete(r.conns, c.id)
		delete(r.state, c.id)
	}
	empty := len(r.conns) == 0
	r.mu.Unlock()
	if out.removed && empty && r.onEmpty != nil {
		r.onEmpty()
	}
	return out
}

// size reports the current connection count. Used by tests and the
// IsRoomActive probe via the hub. Read-only — takes RLock so concurrent
// IsRoomActive probes and broadcasts can run alongside.
func (r *Room) size() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.conns)
}

// isJoined reports whether the connection has completed its join
// handshake.
func (r *Room) isJoined(id string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.state[id]
	return ok && s.joined
}

// setClientMetadata stashes the client-supplied displayName and color
// under the room lock so concurrent broadcasts / presence iterations see
// consistent data. Returns false if the connection is no longer in the
// room.
func (r *Room) setClientMetadata(id, displayName, color string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.state[id]
	if !ok {
		return false
	}
	s.displayName = displayName
	s.color = color
	return true
}

// markJoined makes a connection visible to room broadcasts and presence
// snapshots after its join catch-up frames have been enqueued.
func (r *Room) markJoined(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.state[id]
	if !ok {
		return false
	}
	s.joined = true
	return true
}

// setAwareness stores the latest opaque awareness payload for presence-
// list snapshots. The caller is responsible for validating that the conn
// joined (via isJoined or by relying on broadcast/presence's join filter).
func (r *Room) setAwareness(id string, awareness json.RawMessage) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.state[id]
	if !ok {
		return false
	}
	s.awareness = awareness
	return true
}

// effectiveDisplayName returns the client-supplied display name when
// non-empty, otherwise the user's canonical name. Callers MUST hold
// r.mu (read or write).
func effectiveDisplayName(c *Conn, s *connState) string {
	if s != nil && s.displayName != "" {
		return s.displayName
	}
	return c.user.DisplayName
}

// snapshotDisplayName returns the current effective display name for
// connID under RLock. Used by handleAwareness / leave broadcasts when
// they build a frame from outside the room lock.
func (r *Room) snapshotDisplayName(c *Conn) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return effectiveDisplayName(c, r.state[c.id])
}

// presences returns a snapshot of joined presences excluding exceptID.
// Connections that have not yet sent MsgTypeJoin are skipped so newcomers
// don't see ghosts. The viewer of the list never appears in their own list.
//
// Read-only — takes RLock. Concurrent presence calls + broadcasts can
// proceed in parallel; only a writer (add/remove/markJoined/setAwareness)
// serializes them.
func (r *Room) presences(exceptID string) []Presence {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Presence, 0, len(r.conns))
	for _, c := range r.conns {
		s := r.state[c.id]
		if s == nil || !s.joined || c.id == exceptID {
			continue
		}
		out = append(out, Presence{
			ConnectionID: c.id,
			UserID:       c.user.ID.String(),
			DisplayName:  effectiveDisplayName(c, s),
			Color:        s.color,
			Role:         c.role,
			Awareness:    s.awareness,
		})
	}
	return out
}

// broadcast enqueues msg on every joined connection except exceptID. Used
// for doc-update fan-out and awareness/leave/join announcements.
//
// The target slice is built under RLock and the actual enqueue happens
// outside the lock — a slow consumer would otherwise stall the whole
// room while it gets force-closed. RLock means concurrent broadcasts
// fan out in parallel; only adds/removes/markJoined serialize them.
func (r *Room) broadcast(msg ServerMessage, exceptID string) {
	r.mu.RLock()
	targets := make([]*Conn, 0, len(r.conns))
	for _, c := range r.conns {
		if c.id == exceptID {
			continue
		}
		s := r.state[c.id]
		if s == nil || !s.joined {
			continue
		}
		targets = append(targets, c)
	}
	r.mu.RUnlock()
	for _, c := range targets {
		c.enqueue(msg)
	}
}
