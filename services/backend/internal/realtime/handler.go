package realtime

import (
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// maxInboundFrameBytes caps any single inbound websocket frame. Yjs
// updates and awareness payloads are well under this in practice; the
// limit bounds memory per connection and prevents adversarial large
// frames. Set explicitly so a library default change cannot silently
// loosen the limit.
const maxInboundFrameBytes = 64 * 1024

// Upgrade accepts the websocket connection, enforces the Origin allowlist
// derived from the configured public app origins, and then hands off to
// hub.Serve. It is the only public entry point the HTTP layer needs.
//
// allowedOrigins is the comma-separated list of public origins (same value
// CORS uses); only requests with an Origin header whose host matches one
// of these origins are accepted. Browsers always send Origin on WebSocket
// upgrades, so this is the cross-site protection the technical design
// requires in lieu of CSRF on the upgrade itself.
func (h *Hub) Upgrade(
	w http.ResponseWriter,
	r *http.Request,
	pageID uuid.UUID,
	user repository.User,
	role string,
	allowedOrigins []string,
) {
	patterns := originPatterns(allowedOrigins)
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns:  patterns,
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		// Accept already wrote the HTTP error response on failure.
		h.logger.Debug("ws accept failed",
			slog.String("page_id", pageID.String()),
			slog.String("user_id", user.ID.String()),
			slog.Any("error", err))
		return
	}
	ws.SetReadLimit(maxInboundFrameBytes)
	h.Serve(r.Context(), ws, pageID, user, role)
}

// originPatterns converts a list of origins like "https://app.flodraw.com"
// into the host-only patterns coder/websocket expects.
func originPatterns(origins []string) []string {
	if len(origins) == 0 {
		return nil
	}
	out := make([]string, 0, len(origins))
	for _, o := range origins {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		// coder/websocket matches OriginPatterns against the Origin
		// header's host (no scheme). Parse the URL to extract it.
		u, err := url.Parse(o)
		if err != nil || u.Host == "" {
			// Treat as a raw host pattern (e.g. "localhost:5173").
			out = append(out, o)
			continue
		}
		out = append(out, u.Host)
	}
	return out
}
