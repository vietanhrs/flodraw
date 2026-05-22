package realtime

import (
	"fmt"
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
//
// Originally we tolerated patterns that failed url.Parse by passing them
// through as raw strings — that meant a config typo like "*.foo.com"
// (which Parse returns with empty host) would slip into OriginPatterns,
// where coder/websocket's matcher interprets "*" as a wildcard. Net
// effect: an over-permissive allowlist that the operator never asked
// for. ValidatePublicOrigins below is now called at startup to reject
// such configs loudly; originPatterns itself silently drops any entry
// that fails to parse to (scheme + host), so even if validation is
// skipped no bad pattern leaks into OriginPatterns.
func originPatterns(origins []string) []string {
	if len(origins) == 0 {
		return nil
	}
	out := make([]string, 0, len(origins))
	for _, o := range origins {
		host, err := parseOriginHost(o)
		if err != nil {
			continue
		}
		out = append(out, host)
	}
	return out
}

// parseOriginHost extracts the host portion of an origin string. The
// origin MUST be a full http:// or https:// URL with a non-empty host
// and no path / query / fragment — anything else is rejected so we
// don't silently accept ambiguous configurations (e.g. "*.foo.com",
// which url.Parse happily returns with empty host).
func parseOriginHost(origin string) (string, error) {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return "", fmt.Errorf("origin is empty")
	}
	u, err := url.Parse(origin)
	if err != nil {
		return "", fmt.Errorf("parse origin %q: %w", origin, err)
	}
	switch u.Scheme {
	case "http", "https":
	default:
		return "", fmt.Errorf("origin %q must use http or https scheme (got %q)", origin, u.Scheme)
	}
	if u.Host == "" {
		return "", fmt.Errorf("origin %q is missing a host", origin)
	}
	if u.Path != "" && u.Path != "/" {
		return "", fmt.Errorf("origin %q must not include a path", origin)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("origin %q must not include a query or fragment", origin)
	}
	if strings.ContainsAny(u.Host, "*?") {
		return "", fmt.Errorf("origin %q must not contain wildcard characters", origin)
	}
	return u.Host, nil
}

// ValidatePublicOrigins is called at startup to reject misconfigured
// origin lists before the server starts serving requests. Returns an
// error if any non-empty entry in the comma-separated list fails to
// parse to a strict (http|https)://host[:port] form.
func ValidatePublicOrigins(raw string) error {
	for _, o := range strings.Split(raw, ",") {
		if strings.TrimSpace(o) == "" {
			continue
		}
		if _, err := parseOriginHost(o); err != nil {
			return err
		}
	}
	return nil
}
