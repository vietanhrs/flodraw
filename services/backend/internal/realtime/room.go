package realtime

import (
	"encoding/json"
	"sync"

	"github.com/google/uuid"
)

// defaultMaxConnsPerRoom caps concurrent collaborators on a single page.
// The technical design requires per-page WebSocket connection limits.
const defaultMaxConnsPerRoom = 16

// Room is the in-memory presence + broadcast surface for one page id. The
// authoritative document state lives in PostgreSQL; the room only carries
// live connections and the live presence list, per
// docs/technical-design.md "Realtime Collaboration Design".
//
// Locking model:
//   - mu protects the conn-set (this.conns) AND the per-connection
//     join-state fields (Conn.joined, Conn.displayName, Conn.color,
//     Conn.awareness). See Conn's field-synchronization docstring.
//   - historyMu serializes join replay with persisted doc-update append
//     and broadcast, so a catch-up client cannot miss or duplicate live
//     updates. handleJoin holds it for the entire snapshot + enqueue +
//     markJoined sequence; handleDocUpdate holds it for the persist +
//     broadcast sequence.
type Room struct {
	pageID   uuid.UUID
	maxConns int

	mu        sync.Mutex
	historyMu sync.Mutex
	conns     map[string]*Conn

	// onEmpty is invoked when the last connection leaves so the hub can
	// drop the room from its registry. Set by the hub at room creation.
	onEmpty func()
}

func newRoom(pageID uuid.UUID, onEmpty func()) *Room {
	return &Room{
		pageID:   pageID,
		maxConns: defaultMaxConnsPerRoom,
		conns:    make(map[string]*Conn),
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
	return addOK
}

// remove unregisters a connection and fires onEmpty when the room empties.
// Safe to call multiple times for the same connection. The return values
// tell callers whether a connection was removed and whether it had
// completed join — the hub uses wasJoined to decide whether to broadcast
// a leave awareness frame (no point announcing a leave for a conn that
// no peer ever saw).
func (r *Room) remove(connectionID string) (removed, wasJoined bool) {
	r.mu.Lock()
	c, present := r.conns[connectionID]
	wasJoined = present && c.joined
	if present {
		delete(r.conns, connectionID)
	}
	empty := len(r.conns) == 0
	r.mu.Unlock()
	if present && empty && r.onEmpty != nil {
		r.onEmpty()
	}
	return present, wasJoined
}

// size reports the current connection count. Used by tests and the
// IsRoomActive probe via the hub.
func (r *Room) size() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.conns)
}

// isJoined reads the joined flag under the room lock. Used by message
// handlers so the check does not race the writer in markJoined.
func (r *Room) isJoined(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.conns[id]
	return ok && c.joined
}

// setClientMetadata stashes the client-supplied displayName and color on
// the connection under the room lock so concurrent broadcasts/presence
// iterations see consistent data. Returns false if the connection is no
// longer in the room.
func (r *Room) setClientMetadata(id, displayName, color string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.conns[id]
	if !ok {
		return false
	}
	c.displayName = displayName
	c.color = color
	return true
}

// markJoined makes a connection visible to room broadcasts and presence
// snapshots after its join catch-up frames have been enqueued.
func (r *Room) markJoined(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.conns[id]
	if !ok {
		return false
	}
	c.joined = true
	return true
}

// setAwareness stores the latest opaque awareness payload for presence-
// list snapshots. The caller is responsible for validating that the conn
// joined (via isJoined or by relying on broadcast/presence's join filter).
func (r *Room) setAwareness(id string, awareness json.RawMessage) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.conns[id]
	if !ok {
		return false
	}
	c.awareness = awareness
	return true
}

// presences returns a snapshot of joined presences excluding exceptID.
// Connections that have not yet sent MsgTypeJoin are skipped so newcomers
// don't see ghosts. The viewer of the list never appears in their own list.
func (r *Room) presences(exceptID string) []Presence {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Presence, 0, len(r.conns))
	for _, c := range r.conns {
		if !c.joined || c.id == exceptID {
			continue
		}
		out = append(out, c.Presence())
	}
	return out
}

// broadcast enqueues msg on every joined connection except exceptID. Used
// for doc-update fan-out and awareness/leave/join announcements.
func (r *Room) broadcast(msg ServerMessage, exceptID string) {
	r.mu.Lock()
	targets := make([]*Conn, 0, len(r.conns))
	for _, c := range r.conns {
		if c.id == exceptID || !c.joined {
			continue
		}
		targets = append(targets, c)
	}
	r.mu.Unlock()
	// enqueue outside the lock — a slow consumer would otherwise stall
	// the whole room while it gets force-closed.
	for _, c := range targets {
		c.enqueue(msg)
	}
}
