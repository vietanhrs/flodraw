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
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/realtime"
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
	pageService              *service.PageService
	folderService            *service.FolderService
	teamService              *service.TeamService
	realtimeHub              *realtime.Hub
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
	pages *service.PageService,
	folders *service.FolderService,
	teams *service.TeamService,
	hub *realtime.Hub,
) *Server {
	return &Server{
		cfg:                      cfg,
		logger:                   logger,
		authService:              auth,
		emailVerificationService: emailVerif,
		userService:              users,
		categoryService:          categories,
		templateService:          templates,
		pageService:              pages,
		folderService:            folders,
		teamService:              teams,
		realtimeHub:              hub,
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

		// Public-by-token route (no session, payload carries authz).
		// Per OpenAPI POST /v1/invites/decline overrides security: [].
		r.Post("/invites/decline", s.handleDeclineInvite)

		// Public read route — anyone can fetch a published page.
		r.Get("/public/pages/{slug}", s.handlePublicPage)

		// Authenticated routes.
		r.Group(func(r chi.Router) {
			r.Use(s.requireSession)

			// Reads — session only.
			r.Get("/auth/csrf", s.handleCSRF)
			r.Get("/me", s.handleMe)
			r.Get("/categories", s.handleListCategories)
			r.Get("/templates", s.handleListTemplates)
			r.Get("/templates/{templateID}", s.handleGetTemplate)
			r.Get("/pages", s.handleListPages)
			r.Get("/pages/{pageID}", s.handleGetPage)
			r.Get("/folders", s.handleListFolders)
			r.Get("/folders/{folderID}", s.handleGetFolder)

			// Mutating session-authed routes — also require CSRF.
			r.Group(func(r chi.Router) {
				r.Use(s.requireCSRF)
				r.Post("/auth/logout", s.handleLogout)
				r.Post("/auth/email/verification", s.handleSendEmailVerification)

				r.Post("/pages", s.handleCreatePage)
				r.Patch("/pages/{pageID}", s.handleUpdatePage)
				r.Delete("/pages/{pageID}", s.handleDeletePage)
				r.Post("/pages/{pageID}/duplicate", s.handleDuplicatePage)
				r.Post("/pages/{pageID}/publish", s.handlePublishPage)
				r.Delete("/pages/{pageID}/publish", s.handleUnpublishPage)
				r.Put("/pages/{pageID}/folders/{folderID}", s.handleAddPageToFolder)
				r.Delete("/pages/{pageID}/folders/{folderID}", s.handleRemovePageFromFolder)

				r.Post("/folders", s.handleCreateFolder)
				r.Patch("/folders/{folderID}", s.handleRenameFolder)
				r.Delete("/folders/{folderID}", s.handleDeleteFolder)

				r.Post("/invites/accept", s.handleAcceptInvite)
			})

			// Realtime collaboration upgrade endpoint (step 11).
			r.Get("/pages/{pageID}/collaboration", s.handleCollaboration)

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

			// Teams subtree. GET routes are session-only; the CSRF
			// middleware short-circuits on GET/HEAD/OPTIONS so it is
			// safe to apply across the whole subtree.
			r.Route("/teams", func(r chi.Router) {
				r.Use(s.requireCSRF)
				r.Get("/{teamID}/members", s.handleListTeamMembers)
				r.Post("/{teamID}/members", s.handleInviteTeamMember)
				r.Patch("/{teamID}/members/{userID}", s.handleUpdateTeamMemberRole)
				r.Delete("/{teamID}/members/{userID}", s.handleRemoveTeamMember)
				r.Get("/{teamID}/invites", s.handleListTeamInvites)
				r.Delete("/{teamID}/invites/{inviteID}", s.handleCancelTeamInvite)
				r.Post("/{teamID}/invites/{inviteID}/resend", s.handleResendTeamInvite)
			})
		})
	})
}

// handleCollaboration upgrades the request to a websocket after enforcing:
//   - authenticated session (session middleware ran upstream)
//   - the user is a member of the page's team (viewers are rejected because
//     docs/technical-design.md says they cannot collaborate)
//   - the page exists and is not soft-deleted
//
// The websocket library performs the Origin check against the configured
// public origins; that is the cross-site protection for the upgrade. CSRF
// is not applied because the WebSocket handshake is a GET and the Origin
// check provides the equivalent guarantee.
func (s *Server) handleCollaboration(w http.ResponseWriter, r *http.Request) {
	pageID, ok := parseUUIDParam(w, r, "pageID")
	if !ok {
		return
	}
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	access, err := s.pageService.ResolvePageAccess(r.Context(), pageID, user.ID)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	// Viewers cannot collaborate per docs/technical-design.md "Team
	// members with viewer role can read/preview pages but cannot edit or
	// collaborate." Surface as 403 before upgrading the connection.
	if access.Role != "owner" && access.Role != "editor" {
		writeError(w, http.StatusForbidden, "forbidden", "viewers cannot collaborate")
		return
	}
	allowedOrigins := splitOrigins(s.cfg.HTTP.PublicOrigin)
	s.realtimeHub.Upgrade(w, r, pageID, user, access.Role, allowedOrigins)
}

// splitOrigins parses a comma-separated origin list as configured for the
// public app. Trimmed; empty entries are dropped.
func splitOrigins(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func notImplemented(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotImplemented)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "not_implemented"})
}
