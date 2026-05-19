package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

// ----- User-facing -----

func (s *Server) handleListCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := s.categoryService.List(r.Context(), false)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": toCategoryBodies(cats)})
}

// ----- Admin -----

type upsertCategoryRequest struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	SortOrder *int   `json:"sortOrder"`
	IsActive  *bool  `json:"isActive"`
}

func (s *Server) handleAdminListCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := s.categoryService.List(r.Context(), true)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": toCategoryBodies(cats)})
}

func (s *Server) handleAdminCreateCategory(w http.ResponseWriter, r *http.Request) {
	var req upsertCategoryRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "malformed JSON")
		return
	}
	cat, err := s.categoryService.Create(r.Context(), service.CategoryUpsertInput{
		Slug: req.Slug, Name: req.Name, SortOrder: req.SortOrder, IsActive: req.IsActive,
	})
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCategoryBody(cat))
}

func (s *Server) handleAdminUpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "categoryID")
	if !ok {
		return
	}
	var req upsertCategoryRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "malformed JSON")
		return
	}
	cat, err := s.categoryService.Update(r.Context(), id, service.CategoryUpsertInput{
		Slug: req.Slug, Name: req.Name, SortOrder: req.SortOrder, IsActive: req.IsActive,
	})
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, toCategoryBody(cat))
}

func (s *Server) handleAdminDeactivateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "categoryID")
	if !ok {
		return
	}
	if err := s.categoryService.Deactivate(r.Context(), id); err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseUUIDParam(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	raw := chi.URLParam(r, name)
	id, err := uuid.Parse(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid uuid: "+name)
		return uuid.Nil, false
	}
	return id, true
}

// Ensure encoding/json is used (handler shares it for marshalling).
var _ = json.RawMessage(nil)
