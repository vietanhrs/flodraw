// Package realtime owns the collaboration WebSocket protocol: per-page rooms,
// presence (awareness) tracking, CRDT update broadcast, and persistence to
// page_collaboration_updates / page_collaboration_states.
//
// See docs/technical-design.md "Realtime Collaboration Design" for the
// protocol envelopes and snapshot lifecycle this package implements.
//
// Protocol summary (JSON envelopes; binary CRDT updates are base64-encoded
// inside MsgTypeDocUpdate frames):
//
//	Client → Server: join, awareness, doc-update, leave
//	Server → Client: joined, presence-list, awareness, doc-update, error, kicked
//
// Authentication and team-role authorization are enforced by the HTTP layer
// BEFORE the websocket upgrade; viewers cannot connect. The hub trusts the
// (user, role) pair handed to Hub.Serve.
package realtime
