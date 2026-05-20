package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// FolderService owns folder use cases: list/create/get/rename/delete and
// returning the folder's contained pages for GET /v1/folders/{id}.
type FolderService struct {
	pool    *pgxpool.Pool
	folders *repository.FolderRepo
	pages   *repository.PageRepo
	users   *repository.UserRepo
	teams   *repository.TeamRepo
}

// NewFolderService wires deps.
func NewFolderService(pool *pgxpool.Pool, folders *repository.FolderRepo, pages *repository.PageRepo, users *repository.UserRepo, teams *repository.TeamRepo) *FolderService {
	return &FolderService{pool: pool, folders: folders, pages: pages, users: users, teams: teams}
}

// FolderDetail bundles a folder with the page summaries it contains.
type FolderDetail struct {
	Folder repository.Folder
	Pages  []*PageWithMeta
}

// CreateFolderInput is the validated payload for CreateFolder.
type CreateFolderInput struct {
	TeamID uuid.UUID
	Name   string
}

// CreateFolder inserts a new folder.
func (s *FolderService) CreateFolder(ctx context.Context, in CreateFolderInput, actorID uuid.UUID) (repository.Folder, error) {
	if err := s.requireTeamRole(ctx, in.TeamID, actorID, true); err != nil {
		return repository.Folder{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return repository.Folder{}, ErrInvalidInput
	}
	f, err := s.folders.CreateFolder(ctx, s.pool, repository.CreateFolderInput{
		TeamID: in.TeamID, Name: name, CreatedBy: actorID,
	})
	if err != nil {
		return repository.Folder{}, fmt.Errorf("create folder: %w", err)
	}
	return f, nil
}

// ListFolders returns folders the caller can see.
func (s *FolderService) ListFolders(ctx context.Context, teamID *uuid.UUID, actorID uuid.UUID) ([]repository.Folder, error) {
	if teamID != nil {
		if err := s.requireTeamRole(ctx, *teamID, actorID, false); err != nil {
			return nil, err
		}
	}
	folders, err := s.folders.ListFoldersForUser(ctx, s.pool, actorID, teamID)
	if err != nil {
		return nil, fmt.Errorf("list folders: %w", err)
	}
	return folders, nil
}

// GetFolderDetail loads the folder and its contained pages.
func (s *FolderService) GetFolderDetail(ctx context.Context, folderID uuid.UUID, actorID uuid.UUID, pageSvc *PageService) (*FolderDetail, error) {
	folder, err := s.folders.GetActiveFolderByID(ctx, s.pool, folderID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrFolderNotFound
		}
		return nil, err
	}
	if err := s.requireTeamRole(ctx, folder.TeamID, actorID, false); err != nil {
		return nil, err
	}
	pages, err := pageSvc.ListPages(ctx, ListPagesInput{FolderID: &folderID}, actorID)
	if err != nil {
		return nil, err
	}
	return &FolderDetail{Folder: folder, Pages: pages}, nil
}

// RenameFolder updates the name. Editor or owner role required.
func (s *FolderService) RenameFolder(ctx context.Context, folderID uuid.UUID, name string, actorID uuid.UUID) (repository.Folder, error) {
	folder, err := s.folders.GetActiveFolderByID(ctx, s.pool, folderID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return repository.Folder{}, ErrFolderNotFound
		}
		return repository.Folder{}, err
	}
	if err := s.requireTeamRole(ctx, folder.TeamID, actorID, true); err != nil {
		return repository.Folder{}, err
	}
	if strings.TrimSpace(name) == "" {
		return repository.Folder{}, ErrInvalidInput
	}
	f, err := s.folders.RenameFolder(ctx, s.pool, folderID, name, actorID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return repository.Folder{}, ErrFolderNotFound
		}
		return repository.Folder{}, err
	}
	return f, nil
}

// DeleteFolder soft-deletes. folder_pages rows are intentionally kept;
// the ensure_folder_page_same_team trigger forbids new links to the
// deleted folder.
func (s *FolderService) DeleteFolder(ctx context.Context, folderID, actorID uuid.UUID) error {
	folder, err := s.folders.GetActiveFolderByID(ctx, s.pool, folderID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrFolderNotFound
		}
		return err
	}
	if err := s.requireTeamRole(ctx, folder.TeamID, actorID, true); err != nil {
		return err
	}
	if err := s.folders.SoftDeleteFolder(ctx, s.pool, folderID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrFolderNotFound
		}
		return err
	}
	return nil
}

func (s *FolderService) requireTeamRole(ctx context.Context, teamID, userID uuid.UUID, requireEdit bool) error {
	role, err := s.teams.GetMembership(ctx, s.pool, teamID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrForbidden
		}
		return fmt.Errorf("check team membership: %w", err)
	}
	if requireEdit && role == "viewer" {
		return ErrForbidden
	}
	return nil
}
