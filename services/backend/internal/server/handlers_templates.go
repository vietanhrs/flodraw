package server

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"

	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

// ----- User-facing -----

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	in := service.TemplateListInput{ForAdmin: false}
	if raw := r.URL.Query().Get("categoryId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid categoryId")
			return
		}
		in.CategoryID = &id
	}
	templates, err := s.templateService.List(r.Context(), in)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": toTemplateSummaryBodies(templates)})
}

func (s *Server) handleGetTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "templateID")
	if !ok {
		return
	}
	t, err := s.templateService.Get(r.Context(), id, false)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, toTemplateBody(t))
}

// ----- Admin -----

type upsertTemplateRequest struct {
	CategoryID             uuid.UUID       `json:"categoryId"`
	Slug                   string          `json:"slug"`
	Name                   string          `json:"name"`
	Description            *string         `json:"description"`
	InitialPageData        json.RawMessage `json:"initialPageData"`
	InitialPageDataVersion int             `json:"initialPageDataVersion"`
	PreviewHTML            *string         `json:"previewHtml"`
	SortOrder              *int            `json:"sortOrder"`
	IsActive               *bool           `json:"isActive"`
}

func (req *upsertTemplateRequest) toInput() service.TemplateUpsertInput {
	return service.TemplateUpsertInput{
		CategoryID:             req.CategoryID,
		Slug:                   req.Slug,
		Name:                   req.Name,
		Description:            req.Description,
		InitialPageData:        req.InitialPageData,
		InitialPageDataVersion: req.InitialPageDataVersion,
		PreviewHTML:            req.PreviewHTML,
		SortOrder:              req.SortOrder,
		IsActive:               req.IsActive,
	}
}

func (s *Server) handleAdminGetTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "templateID")
	if !ok {
		return
	}
	t, err := s.templateService.Get(r.Context(), id, true)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, toTemplateBody(t))
}

func (s *Server) handleAdminListTemplates(w http.ResponseWriter, r *http.Request) {
	templates, err := s.templateService.List(r.Context(), service.TemplateListInput{ForAdmin: true})
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": toTemplateBodies(templates)})
}

func (s *Server) handleAdminCreateTemplate(w http.ResponseWriter, r *http.Request) {
	var req upsertTemplateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "malformed JSON")
		return
	}
	actor, _ := userFromContext(r.Context())
	t, err := s.templateService.Create(r.Context(), req.toInput(), actor.ID)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTemplateBody(t))
}

func (s *Server) handleAdminUpdateTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "templateID")
	if !ok {
		return
	}
	var req upsertTemplateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "malformed JSON")
		return
	}
	actor, _ := userFromContext(r.Context())
	t, err := s.templateService.Update(r.Context(), id, req.toInput(), actor.ID)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, toTemplateBody(t))
}

func (s *Server) handleAdminDeactivateTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "templateID")
	if !ok {
		return
	}
	if err := s.templateService.Deactivate(r.Context(), id); err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
