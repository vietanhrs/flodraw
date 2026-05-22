// Package jsonutil holds small JSON validation helpers shared across
// packages. Keep dependency-light: stdlib only, no internal/ imports,
// so any package (service, realtime, repo) can use it without creating
// a cycle.
package jsonutil

import (
	"bytes"
	"encoding/json"
)

// IsObject reports whether raw is a syntactically valid top-level JSON
// object. Leading/trailing whitespace is tolerated; the first
// non-whitespace byte must be `{` and the whole input must parse.
//
// Used by:
//   - service.PageService — validating pageData payloads on create /
//     update / publish before any DB mutation.
//   - realtime.Hub — validating pageData on incoming doc-update frames
//     before opening the transaction that projects the snapshot.
//
// Returns false for arrays, scalars, null, and malformed input.
func IsObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed)
}
