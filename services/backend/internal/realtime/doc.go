// Package realtime owns the collaboration WebSocket protocol: per-page rooms,
// presence (awareness) tracking, CRDT update broadcast, persistence to
// page_collaboration_updates, and the snapshot/compactor lifecycle that
// projects CRDT state back to pages.page_data.
//
// See docs/technical-design.md "Realtime Collaboration Design" for the
// protocol envelopes and snapshot lifecycle this package implements.
package realtime
