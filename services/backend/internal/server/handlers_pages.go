package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

// ----- Page handlers -----

func (s *Server) handleListPages(w http.ResponseWriter, r *http.Request) {
	in := service.ListPagesInput{}
	q := r.URL.Query()

	if raw := q.Get("teamId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid teamId")
			return
		}
		in.TeamID = &id
	}
	if raw := q.Get("folderId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid folderId")
			return
		}
		in.FolderID = &id
	}
	if raw := q.Get("published"); raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid published flag")
			return
		}
		in.Published = &b
	}
	in.Query = q.Get("q")

	actor, _ := userFromContext(r.Context())
	pages, err := s.pageService.ListPages(r.Context(), in, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"pages": toPageSummaries(pages, s.pageService.PublishedURL),
	})
}

type createPageRequest struct {
	TeamID          uuid.UUID       `json:"teamId"`
	TemplateID      *uuid.UUID      `json:"templateId,omitempty"`
	Title           *string         `json:"title,omitempty"`
	PageData        json.RawMessage `json:"pageData,omitempty"`
	PageDataVersion *int            `json:"pageDataVersion,omitempty"`
	FolderIDs       []uuid.UUID     `json:"folderIds,omitempty"`
}

func (s *Server) handleCreatePage(w http.ResponseWriter, r *http.Request) {
	var req createPageRequest
	if err := decodeJSONLimited(r, &req, bodyCapLarge); err != nil {
		writeDecodeError(w, err)
		return
	}
	if req.TeamID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "teamId is required")
		return
	}
	actor, _ := userFromContext(r.Context())
	page, err := s.pageService.CreatePage(r.Context(), service.CreatePageInput{
		TeamID: req.TeamID, TemplateID: req.TemplateID, Title: req.Title,
		PageData: req.PageData, PageDataVersion: req.PageDataVersion, FolderIDs: req.FolderIDs,
	}, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toPage(page, s.pageService.PublishedURL))
}

func (s *Server) handleGetPage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "pageID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	page, err := s.pageService.GetPage(r.Context(), id, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toPage(page, s.pageService.PublishedURL))
}

type updatePageRequest struct {
	Title           *string         `json:"title,omitempty"`
	PageData        json.RawMessage `json:"pageData,omitempty"`
	PageDataVersion *int            `json:"pageDataVersion,omitempty"`
}

func (s *Server) handleUpdatePage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "pageID")
	if !ok {
		return
	}
	var req updatePageRequest
	if err := decodeJSONLimited(r, &req, bodyCapLarge); err != nil {
		writeDecodeError(w, err)
		return
	}
	actor, _ := userFromContext(r.Context())
	page, err := s.pageService.UpdatePage(r.Context(), id, service.UpdatePageInput{
		Title: req.Title, PageData: req.PageData, PageDataVersion: req.PageDataVersion,
	}, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toPage(page, s.pageService.PublishedURL))
}

func (s *Server) handleDeletePage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "pageID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	if err := s.pageService.DeletePage(r.Context(), id, actor.ID); err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type duplicatePageRequest struct {
	Title     *string     `json:"title,omitempty"`
	FolderIDs []uuid.UUID `json:"folderIds,omitempty"`
}

func (s *Server) handleDuplicatePage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "pageID")
	if !ok {
		return
	}
	var req duplicatePageRequest
	if r.ContentLength > 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeDecodeError(w, err)
			return
		}
	}
	actor, _ := userFromContext(r.Context())
	page, err := s.pageService.DuplicatePage(r.Context(), id, service.DuplicatePageInput{
		Title: req.Title, FolderIDs: req.FolderIDs,
	}, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toPage(page, s.pageService.PublishedURL))
}

type publishPageRequest struct {
	Slug                *string         `json:"slug,omitempty"`
	PageData            json.RawMessage `json:"pageData,omitempty"`
	PreviewHTML         *string         `json:"previewHtml,omitempty"`
	CollaborationUpdate string          `json:"collaborationUpdate,omitempty"`
}

func (s *Server) handlePublishPage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "pageID")
	if !ok {
		return
	}
	// Publish is one of two endpoints (along with /duplicate) where the
	// request body is OPTIONAL — POSTing with no body just publishes
	// the current state. Always try to decode; io.EOF means an empty
	// body and leaves the request struct at its zero values. Any other
	// error (malformed JSON, body over cap, trailing junk) goes through
	// the central decoder-error mapper so an oversized payload returns
	// 413 here just like on every other handler.
	var req publishPageRequest
	if err := decodeJSONLimited(r, &req, bodyCapLarge); err != nil && !errors.Is(err, io.EOF) {
		writeDecodeError(w, err)
		return
	}
	var collaborationUpdate []byte
	if req.CollaborationUpdate != "" {
		decoded, err := base64.StdEncoding.DecodeString(req.CollaborationUpdate)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid collaborationUpdate")
			return
		}
		collaborationUpdate = decoded
	}
	actor, _ := userFromContext(r.Context())
	page, err := s.pageService.PublishPage(r.Context(), id, service.PublishPageInput{
		Slug:                req.Slug,
		PageData:            req.PageData,
		PreviewHTML:         req.PreviewHTML,
		CollaborationUpdate: collaborationUpdate,
	}, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toPage(page, s.pageService.PublishedURL))
}

func (s *Server) handleUnpublishPage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "pageID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	page, err := s.pageService.UnpublishPage(r.Context(), id, actor.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toPage(page, s.pageService.PublishedURL))
}

func (s *Server) handleAddPageToFolder(w http.ResponseWriter, r *http.Request) {
	pageID, ok := parseUUIDParam(w, r, "pageID")
	if !ok {
		return
	}
	folderID, ok := parseUUIDParam(w, r, "folderID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	if err := s.pageService.AddPageToFolder(r.Context(), pageID, folderID, actor.ID); err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRemovePageFromFolder(w http.ResponseWriter, r *http.Request) {
	pageID, ok := parseUUIDParam(w, r, "pageID")
	if !ok {
		return
	}
	folderID, ok := parseUUIDParam(w, r, "folderID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	if err := s.pageService.RemovePageFromFolder(r.Context(), pageID, folderID, actor.ID); err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
