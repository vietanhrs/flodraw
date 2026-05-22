package server

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

// maxPublicSlugLen mirrors the service-side cap (resolvePublishSlug
// rejects > 100). Apply it here too so a non-conforming URL fails fast
// without taking a DB roundtrip.
const maxPublicSlugLen = 100

// handlePublicPage serves the latest published snapshot of a page. No auth.
// Slug is taken from the URL path and validated to be lowercase ascii-safe
// + length-bounded before any DB lookup.
func (s *Server) handlePublicPage(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	if !validPublicSlug(slug) {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid slug")
		return
	}
	page, err := s.pageService.GetPublicPage(r.Context(), slug)
	if err != nil {
		writeServiceError(w, r, err)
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

// validPublicSlug rejects anything that wouldn't pass service.validSlug
// (the writer-side validator). Defense in depth: parameterized SQL
// already makes the read path safe, but bouncing the obvious garbage
// in the handler avoids a DB roundtrip and keeps the contract explicit.
func validPublicSlug(s string) bool {
	if s == "" || len(s) > maxPublicSlugLen {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-':
		default:
			return false
		}
	}
	return true
}
