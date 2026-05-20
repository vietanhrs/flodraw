package server

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

// handlePublicPage serves the latest published snapshot of a page. No auth.
// Slug is taken from the URL path and validated to be lowercase ascii-safe.
func (s *Server) handlePublicPage(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	if slug == "" || len(slug) > 100 {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid slug")
		return
	}
	page, err := s.pageService.GetPublicPage(r.Context(), slug)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, publicPageBody{
		Slug:            page.Slug,
		Title:           page.Title,
		PageData:        page.PageData,
		PageDataVersion: page.PageDataVersion,
		PreviewHTML:     page.PreviewHTML,
	})
}
