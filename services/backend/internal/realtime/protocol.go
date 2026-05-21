package realtime

import "encoding/json"

// CRDTProvider tags the binary update format. Yjs is the only provider for
// MVP; the schema column exists so a future provider can run in parallel
// without a migration.
const CRDTProvider = "yjs"

// Message type constants follow docs/technical-design.md "WebSocket auth
// and protocol".

// Client-to-server message types.
const (
	MsgTypeJoin      = "join"
	MsgTypeAwareness = "awareness"
	MsgTypeDocUpdate = "doc-update"
	MsgTypeLeave     = "leave"
)

// Server-to-client message types.
const (
	MsgTypeJoined       = "joined"
	MsgTypePresenceList = "presence-list"
	MsgTypeError        = "error"
	MsgTypeKicked       = "kicked"
	MsgTypeDocAck       = "doc-ack"
)

// Error codes emitted in MsgTypeError and MsgTypeKicked envelopes. Stable
// so clients can branch on them without parsing the message text.
const (
	ErrCodeInvalidMessage = "invalid_message"
	ErrCodeNotJoined      = "not_joined"
	ErrCodeAlreadyJoined  = "already_joined"
	ErrCodeForbidden      = "forbidden"
	ErrCodeInternal       = "internal_error"
	ErrCodeRateLimited    = "rate_limited"
	ErrCodeRoomFull       = "room_full"
	ErrCodeUnauthorized   = "unauthorized"
	ErrCodeRoleChanged    = "role_changed"
)

// ClientMessage is the union over messages a client may send. Optional
// fields are filled in by message type; unknown types are rejected.
type ClientMessage struct {
	Type           string          `json:"type"`
	DisplayName    string          `json:"displayName,omitempty"`
	Color          string          `json:"color,omitempty"`
	Awareness      json.RawMessage `json:"awareness,omitempty"`
	Update         string          `json:"update,omitempty"`
	ClientUpdateID string          `json:"clientUpdateId,omitempty"`
	PageData       json.RawMessage `json:"pageData,omitempty"`
	PreviewHTML    *string         `json:"previewHtml,omitempty"`
}

// Presence is one entry of the presence-list and is also the shape used to
// describe a new joiner in subsequent awareness frames.
//
// Trust model:
//   - UserID and Role are server-authoritative. Receiving clients MUST
//     treat UserID as the identity source of truth.
//   - DisplayName and Color come from the client's MsgTypeJoin payload
//     and are NOT validated for impersonation. They are presentation-
//     only hints; renderers MUST display them alongside UserID and
//     SHOULD HTML-escape them at render time (the server is a pure
//     relay and does not sanitize string fields).
//   - Awareness is opaque JSON forwarded as-is.
type Presence struct {
	ConnectionID string          `json:"connectionId"`
	UserID       string          `json:"userId"`
	DisplayName  string          `json:"displayName"`
	Color        string          `json:"color,omitempty"`
	Role         string          `json:"role"`
	Awareness    json.RawMessage `json:"awareness,omitempty"`
}

// ServerMessage is the union over messages the server may send. Fields are
// omitempty so each envelope only carries the keys relevant to its type.
type ServerMessage struct {
	Type           string          `json:"type"`
	ConnectionID   string          `json:"connectionId,omitempty"`
	UserID         string          `json:"userId,omitempty"`
	DisplayName    string          `json:"displayName,omitempty"`
	Role           string          `json:"role,omitempty"`
	StateVersion   *int64          `json:"stateVersion,omitempty"`
	State          string          `json:"state,omitempty"`
	Presences      []Presence      `json:"presences,omitempty"`
	Awareness      json.RawMessage `json:"awareness,omitempty"`
	Update         string          `json:"update,omitempty"`
	UpdateID       *int64          `json:"updateId,omitempty"`
	ClientUpdateID string          `json:"clientUpdateId,omitempty"`
	Code           string          `json:"code,omitempty"`
	Message        string          `json:"message,omitempty"`
}
