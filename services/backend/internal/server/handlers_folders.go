package server

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

type createFolderRequest struct {
	TeamID uuid.UUID `json:"teamId"`
	Name   string    `json:"name"`
}

type renameFolderRequest struct {
	Name string `json:"name"`
}

func (s *Server) handleListFolders(w http.ResponseWriter, r *http.Request) {
	var teamID *uuid.UUID
	if raw := r.URL.Query().Get("teamId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid teamId")
			return
		}
		teamID = &id
	}
	actor, _ := userFromContext(r.Context())
	folders, err := s.folderService.ListFolders(r.Context(), teamID, actor.ID)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"folders": toFolders(folders)})
}

func (s *Server) handleCreateFolder(w http.ResponseWriter, r *http.Request) {
	var req createFolderRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "malformed JSON")
		return
	}
	if req.TeamID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "teamId is required")
		return
	}
	actor, _ := userFromContext(r.Context())
	folder, err := s.folderService.CreateFolder(r.Context(), service.CreateFolderInput{
		TeamID: req.TeamID, Name: req.Name,
	}, actor.ID)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, toFolder(folder))
}

func (s *Server) handleGetFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "folderID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	detail, err := s.folderService.GetFolderDetail(r.Context(), id, actor.ID, s.pageService)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, folderDetailBody{
		folderBody: toFolder(detail.Folder),
		Pages:      toPageSummaries(detail.Pages, s.pageService.PublishedURL),
	})
}

func (s *Server) handleRenameFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "folderID")
	if !ok {
		return
	}
	var req renameFolderRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "malformed JSON")
		return
	}
	actor, _ := userFromContext(r.Context())
	folder, err := s.folderService.RenameFolder(r.Context(), id, req.Name, actor.ID)
	if err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, toFolder(folder))
}

func (s *Server) handleDeleteFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "folderID")
	if !ok {
		return
	}
	actor, _ := userFromContext(r.Context())
	if err := s.folderService.DeleteFolder(r.Context(), id, actor.ID); err != nil {
		writeServiceError(w, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
