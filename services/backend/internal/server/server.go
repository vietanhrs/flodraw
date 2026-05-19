// Package server owns REST route registration and the WebSocket upgrade for
// realtime collaboration. Handlers in this package are deliberately thin —
// business logic lives in internal/service, persistence in internal/repository,
// and collaboration rooms in internal/realtime.
//
// All routes are stubs returning 501 Not Implemented until the corresponding
// step in the action plan ships them.
package server

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Server registers the /v1 REST surface and the collaboration WebSocket.
// Handlers are deliberately thin: they delegate to internal/service.
type Server struct {
	logger *slog.Logger
}

// New constructs a Server backed by the given logger.
func New(logger *slog.Logger) *Server {
	return &Server{logger: logger}
}

// Mount attaches the v1 REST routes and the collaboration WebSocket to the
// given router. The OpenAPI surface lives at docs/api/openapi.yaml.
func (s *Server) Mount(r chi.Router) {
	r.Route("/v1", func(r chi.Router) {
		r.Route("/auth", s.routeAuth)
		r.Route("/categories", s.routeCategories)
		r.Route("/templates", s.routeTemplates)
		r.Route("/pages", s.routePages)
		r.Route("/folders", s.routeFolders)
		r.Route("/teams", s.routeTeams)
		r.Route("/invites", s.routeInvites)
		r.Route("/public", s.routePublic)
		r.Route("/admin", s.routeAdmin)
		r.Get("/me", notImplemented)
	})
}

func (s *Server) routeAuth(r chi.Router) {
	r.Get("/csrf", notImplemented)
	r.Post("/signup", notImplemented)
	r.Post("/login", notImplemented)
	r.Post("/logout", notImplemented)
	r.Get("/google/start", notImplemented)
	r.Get("/google/callback", notImplemented)
	r.Post("/email/verification", notImplemented)
	r.Post("/email/verification/confirm", notImplemented)
}

func (s *Server) routeCategories(r chi.Router) {
	r.Get("/", notImplemented)
}

func (s *Server) routeTemplates(r chi.Router) {
	r.Get("/", notImplemented)
	r.Get("/{templateID}", notImplemented)
}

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

func (s *Server) routeAdmin(r chi.Router) {
	r.Route("/categories", func(r chi.Router) {
		r.Get("/", notImplemented)
		r.Post("/", notImplemented)
		r.Patch("/{categoryID}", notImplemented)
		r.Delete("/{categoryID}", notImplemented)
	})
	r.Route("/templates", func(r chi.Router) {
		r.Get("/", notImplemented)
		r.Post("/", notImplemented)
		r.Patch("/{templateID}", notImplemented)
		r.Delete("/{templateID}", notImplemented)
	})
}

// handleCollaboration is the WebSocket upgrade endpoint for realtime editing.
// The actual upgrade and room management live in internal/realtime once the
// realtime milestone (action plan step 11) ships.
func (s *Server) handleCollaboration(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotImplemented, map[string]string{
		"error": "not_implemented",
		"hint":  "realtime collaboration ships in action plan step 11",
	})
}

func notImplemented(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "not_implemented"})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
