// Package httputil holds tiny HTTP helpers that don't fit cleanly into a
// single feature package and were being duplicated between internal/serve
// (lifecycle / healthz / CORS) and internal/server (route handlers).
//
// Keep this package dependency-light: nothing in the project's own
// internal/ tree should be imported here, so any service / repo / realtime
// caller can import these helpers without creating a cycle.
package httputil

import (
	"encoding/json"
	"net/http"
	"strings"
)

// WriteJSON marshals body and writes it as the response with the given
// status code. The Encode error is intentionally ignored — by the time
// it could fire the response headers are already flushed, so the best
// recovery available is whatever the caller wrapped the handler in
// (a panic recoverer logs structured details; the request logger
// records a non-2xx status).
func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// SplitOrigins parses a comma-separated origin list (the value of
// http.public-origin in config). Entries are trimmed; empty entries
// are dropped. Returns a fresh slice each call so callers can safely
// modify the result without aliasing the config value.
//
// The slice is consumed by:
//   - serve/cors.go to populate Access-Control-Allow-Origin.
//   - server/server.go to derive the WebSocket Origin allowlist.
//
// Validation (strict scheme://host[:port], no wildcards) lives in
// realtime.ValidatePublicOrigins and runs at startup; this helper
// only handles the split.
func SplitOrigins(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
