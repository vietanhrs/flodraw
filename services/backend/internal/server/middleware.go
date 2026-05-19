package server

import (
	"errors"
	"net/http"

	"github.com/vietanhrs/flodraw/services/backend/internal/auth"
	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

// sessionLoader reads the session cookie and, if valid, attaches the session
// and user to the request context. Missing or invalid cookies are silent —
// downstream middleware decides whether auth is required.
func (s *Server) sessionLoader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(s.cfg.Auth.Cookie.Name)
		if err != nil || cookie.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		sess, user, err := s.authService.LookupSession(r.Context(), cookie.Value)
		if err != nil {
			if errors.Is(err, service.ErrSessionNotFound) {
				// Cookie is stale — clear it so the browser stops sending it.
				auth.ClearSessionCookie(w, s.cfg.Auth.Cookie)
				next.ServeHTTP(w, r)
				return
			}
			writeServiceError(w, s.logger, err)
			return
		}
		ctx := withSession(r.Context(), sess)
		ctx = withUser(ctx, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireSession returns 401 if no session is on the context.
func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := sessionFromContext(r.Context()); !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireAdmin returns 403 if the current user is not in the admins table.
// Must be mounted after sessionLoader and requireSession.
func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := userFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		isAdmin, err := s.userService.IsAdmin(r.Context(), user.ID)
		if err != nil {
			writeServiceError(w, s.logger, err)
			return
		}
		if !isAdmin {
			writeError(w, http.StatusForbidden, "admin_required", "admin access required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireCSRF validates X-CSRF-Token on mutating methods. GET/HEAD/OPTIONS
// pass through unchanged. Must be mounted after sessionLoader.
func (s *Server) requireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		sess, ok := sessionFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		token := r.Header.Get(auth.CSRFHeaderName)
		if token == "" || !s.authService.VerifyCSRF(sess.ID, token) {
			writeError(w, http.StatusForbidden, "csrf_invalid", "missing or invalid CSRF token")
			return
		}
		next.ServeHTTP(w, r)
	})
}
