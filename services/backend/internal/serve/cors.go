package serve

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
	"github.com/vietanhrs/flodraw/services/backend/internal/httputil"
)

// corsPreflightMaxAge caps how long the browser may cache a successful
// preflight response. 5 minutes matches the upper bound most browsers
// honor; longer values are silently capped client-side anyway.
const corsPreflightMaxAge = 5 * 60 // seconds

// corsMiddleware allows credentialed requests from the configured public app
// origin and any additional comma-separated origins. Cookie-auth across
// origins requires Access-Control-Allow-Credentials and a non-wildcard
// Access-Control-Allow-Origin; the request Origin is echoed only when it
// matches an allowlisted entry.
func (s *Server) corsMiddleware() func(http.Handler) http.Handler {
	allowed := httputil.SplitOrigins(s.cfg.HTTP.PublicOrigin)
	allowedHeaders := strings.Join([]string{
		"Content-Type",
		auth.CSRFHeaderName,
	}, ", ")
	allowedMethods := strings.Join([]string{
		http.MethodGet,
		http.MethodHead,
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
		http.MethodOptions,
	}, ", ")

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && originAllowed(origin, allowed) {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				h.Set("Access-Control-Allow-Credentials", "true")
				h.Add("Vary", "Origin")

				if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
					h.Set("Access-Control-Allow-Methods", allowedMethods)
					h.Set("Access-Control-Allow-Headers", allowedHeaders)
					h.Set("Access-Control-Max-Age", strconv.Itoa(corsPreflightMaxAge))
					h.Add("Vary", "Access-Control-Request-Method")
					h.Add("Vary", "Access-Control-Request-Headers")
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func originAllowed(origin string, allowed []string) bool {
	for _, a := range allowed {
		if origin == a {
			return true
		}
	}
	return false
}
