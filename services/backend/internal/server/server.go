// Package server owns REST route registration and the WebSocket upgrade for
// realtime collaboration. Handlers in this package are deliberately thin:
// they parse input, call a service method, and render the response.
//
// Routes not yet implemented return 501 Not Implemented. As each action plan
// step lands, its stubs are replaced with real handlers.
package server

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

// Server registers the /v1 REST surface and the collaboration WebSocket.
type Server struct {
	cfg                      *config.Config
	logger                   *slog.Logger
	authService              *service.AuthService
	emailVerificationService *service.EmailVerificationService
	userService              *service.UserService
	categoryService          *service.CategoryService
	templateService          *service.TemplateService
}

// New constructs a Server with the services it needs.
func New(
	cfg *config.Config,
	logger *slog.Logger,
	auth *service.AuthService,
	emailVerif *service.EmailVerificationService,
	users *service.UserService,
	categories *service.CategoryService,
	templates *service.TemplateService,
) *Server {
	return &Server{
		cfg:                      cfg,
		logger:                   logger,
		authService:              auth,
		emailVerificationService: emailVerif,
		userService:              users,
		categoryService:          categories,
		templateService:          templates,
	}
}

// Mount attaches the v1 REST routes and the collaboration WebSocket to the
// given router. The OpenAPI surface lives at docs/api/openapi.yaml.
func (s *Server) Mount(r chi.Router) {
	r.Route("/v1", func(r chi.Router) {
		r.Use(s.sessionLoader)

		// Public auth routes — no session required, no CSRF.
		r.Post("/auth/signup", s.handleSignup)
		r.Post("/auth/login", s.handleLogin)
		r.Get("/auth/google/start", notImplemented)
		r.Get("/auth/google/callback", notImplemented)
		r.Post("/auth/email/verification/confirm", s.handleConfirmEmailVerification)

		// Public-by-token routes (no session, payload carries authz).
		r.Route("/invites", s.routeInvites)
		r.Route("/public", s.routePublic)

		// Authenticated routes.
		r.Group(func(r chi.Router) {
			r.Use(s.requireSession)

			// Reads — session only.
			r.Get("/auth/csrf", s.handleCSRF)
			r.Get("/me", s.handleMe)
			r.Get("/categories", s.handleListCategories)
			r.Get("/templates", s.handleListTemplates)
			r.Get("/templates/{templateID}", s.handleGetTemplate)

			// Mutating session-authed routes — also require CSRF.
			r.Group(func(r chi.Router) {
				r.Use(s.requireCSRF)
				r.Post("/auth/logout", s.handleLogout)
				r.Post("/auth/email/verification", s.handleSendEmailVerification)
			})

			// Admin subtree — admins-only, mutators also require CSRF.
			r.Route("/admin", func(r chi.Router) {
				r.Use(s.requireAdmin)
				r.Get("/categories", s.handleAdminListCategories)
				r.Get("/templates", s.handleAdminListTemplates)
				r.Get("/templates/{templateID}", s.handleAdminGetTemplate)
				r.Group(func(r chi.Router) {
					r.Use(s.requireCSRF)
					r.Post("/categories", s.handleAdminCreateCategory)
					r.Patch("/categories/{categoryID}", s.handleAdminUpdateCategory)
					r.Delete("/categories/{categoryID}", s.handleAdminDeactivateCategory)
					r.Post("/templates", s.handleAdminCreateTemplate)
					r.Patch("/templates/{templateID}", s.handleAdminUpdateTemplate)
					r.Delete("/templates/{templateID}", s.handleAdminDeactivateTemplate)
				})
			})

			// Stub routes for endpoints landing in later action plan steps.
			r.Route("/pages", s.routePages)
			r.Route("/folders", s.routeFolders)
			r.Route("/teams", s.routeTeams)
		})
	})
}

// ----- Stub route groups (later action plan steps) -----

func (s *Server) routePages(r chi.Router) {
	r.Get("/", notImplemented)
	r.Post("/", notImplemented)
	r.Get("/{pageID}", notImplemented)
	r.Patch("/{pageID}", notImplemented)
	r.Delete("/{pageID}", notImplemented)
	r.Post("/{pageID}/duplicate", notImplemented)
	r.Post("/{pageID}/publish", notImplemented)
	r.Delete("/{pageID}/publish", notImplemented)
	r.Put("/{pageID}/folders/{folderID}", notImplemented)
	r.Delete("/{pageID}/folders/{folderID}", notImplemented)
	r.Get("/{pageID}/collaboration", s.handleCollaboration)
}

func (s *Server) routeFolders(r chi.Router) {
	r.Get("/", notImplemented)
	r.Post("/", notImplemented)
	r.Get("/{folderID}", notImplemented)
	r.Patch("/{folderID}", notImplemented)
	r.Delete("/{folderID}", notImplemented)
}

func (s *Server) routeTeams(r chi.Router) {
	r.Get("/{teamID}/members", notImplemented)
	r.Post("/{teamID}/members", notImplemented)
	r.Patch("/{teamID}/members/{userID}", notImplemented)
	r.Delete("/{teamID}/members/{userID}", notImplemented)
	r.Get("/{teamID}/invites", notImplemented)
	r.Post("/{teamID}/invites", notImplemented)
	r.Delete("/{teamID}/invites/{inviteID}", notImplemented)
	r.Post("/{teamID}/invites/{inviteID}/resend", notImplemented)
}

func (s *Server) routeInvites(r chi.Router) {
	r.Post("/accept", notImplemented)
	r.Post("/decline", notImplemented)
}

func (s *Server) routePublic(r chi.Router) {
	r.Get("/pages/{slug}", notImplemented)
}

func (s *Server) handleCollaboration(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotImplemented, map[string]string{
		"error": "not_implemented",
		"hint":  "realtime collaboration ships in action plan step 11",
	})
}

func notImplemented(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotImplemented)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "not_implemented"})
}
