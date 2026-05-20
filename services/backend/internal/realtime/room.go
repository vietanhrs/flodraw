package realtime

import (
	"sync"

	"github.com/google/uuid"
)

// Room is the in-memory presence + broadcast surface for one page id. The
// authoritative document state lives in PostgreSQL; the room only carries
// live connections and the live presence list, per
// docs/technical-design.md "Realtime Collaboration Design".
type Room struct {
	pageID uuid.UUID

	mu    sync.Mutex
	conns map[string]*Conn

	// onEmpty is invoked when the last connection leaves so the hub can
	// drop the room from its registry. Set by the hub at room creation.
	onEmpty func()
}

func newRoom(pageID uuid.UUID, onEmpty func()) *Room {
	return &Room{
		pageID:  pageID,
		conns:   make(map[string]*Conn),
		onEmpty: onEmpty,
	}
}

// PageID returns the page this room serves.
func (r *Room) PageID() uuid.UUID { return r.pageID }

// add registers a connection. Returns false if a connection with the same
// id already exists (which would only happen via UUID collision).
func (r *Room) add(c *Conn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.conns[c.id]; exists {
		return false
	}
	r.conns[c.id] = c
	return true
}

// remove unregisters a connection and fires onEmpty when the room empties.
// Safe to call multiple times for the same connection.
func (r *Room) remove(connectionID string) {
	r.mu.Lock()
	_, present := r.conns[connectionID]
	if present {
		delete(r.conns, connectionID)
	}
	empty := len(r.conns) == 0
	r.mu.Unlock()
	if present && empty && r.onEmpty != nil {
		r.onEmpty()
	}
}

// size reports the current connection count. Used by tests and the
// IsRoomActive probe via the hub.
func (r *Room) size() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.conns)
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
