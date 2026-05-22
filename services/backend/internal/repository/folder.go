package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Folder mirrors the folders table.
type Folder struct {
	ID        uuid.UUID
	TeamID    uuid.UUID
	Name      string
	CreatedBy uuid.UUID
	UpdatedBy *uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}

// FolderRepo persists rows in the folders table.
type FolderRepo struct{}

// NewFolderRepo builds a stateless FolderRepo.
func NewFolderRepo() *FolderRepo { return &FolderRepo{} }

const folderColumns = `id, team_id, name, created_by, updated_by, created_at, updated_at`

func scanFolder(row pgx.Row) (Folder, error) {
	var f Folder
	if err := row.Scan(&f.ID, &f.TeamID, &f.Name, &f.CreatedBy, &f.UpdatedBy, &f.CreatedAt, &f.UpdatedAt); err != nil {
		return Folder{}, err
	}
	return f, nil
}

// CreateFolderInput holds the field set for inserts.
type CreateFolderInput struct {
	TeamID    uuid.UUID
	Name      string
	CreatedBy uuid.UUID
}

// CreateFolder inserts a new folder.
func (r *FolderRepo) CreateFolder(ctx context.Context, q Querier, in CreateFolderInput) (Folder, error) {
	const sql = `
INSERT INTO folders (team_id, name, created_by)
VALUES ($1, $2, $3)
RETURNING ` + folderColumns
	row := q.QueryRow(ctx, sql, in.TeamID, strings.TrimSpace(in.Name), in.CreatedBy)
	f, err := scanFolder(row)
	if err != nil {
		return Folder{}, fmt.Errorf("insert folder: %w", err)
	}
	return f, nil
}

// GetFolderByID returns a folder regardless of soft-delete state.
func (r *FolderRepo) GetFolderByID(ctx context.Context, q Querier, id uuid.UUID) (Folder, error) {
	row := q.QueryRow(ctx, `SELECT `+folderColumns+` FROM folders WHERE id = $1`, id)
	f, err := scanFolder(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Folder{}, ErrNotFound
	}
	if err != nil {
		return Folder{}, fmt.Errorf("select folder: %w", err)
	}
	return f, nil
}

// GetActiveFolderByID returns the folder only if it is not soft-deleted.
func (r *FolderRepo) GetActiveFolderByID(ctx context.Context, q Querier, id uuid.UUID) (Folder, error) {
	row := q.QueryRow(ctx, `SELECT `+folderColumns+` FROM folders WHERE id = $1 AND deleted_at IS NULL`, id)
	f, err := scanFolder(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Folder{}, ErrNotFound
	}
	if err != nil {
		return Folder{}, fmt.Errorf("select active folder: %w", err)
	}
	return f, nil
}

// ListFoldersForUser returns non-deleted folders for the teams the user
// belongs to, ordered by name.
func (r *FolderRepo) ListFoldersForUser(ctx context.Context, q Querier, userID uuid.UUID, teamID *uuid.UUID) ([]Folder, error) {
	qb := newQueryBuilder()
	userArg := qb.Add(userID)
	sql := `
SELECT ` + folderColumns + ` FROM folders
WHERE deleted_at IS NULL
  AND team_id IN (SELECT team_id FROM team_members WHERE user_id = ` + userArg + `)`
	if teamID != nil {
		sql += " AND team_id = " + qb.Add(*teamID)
	}
	sql += " ORDER BY name ASC"
	rows, err := q.Query(ctx, sql, qb.Args()...)
	if err != nil {
		return nil, fmt.Errorf("list folders: %w", err)
	}
	defer rows.Close()
	out := make([]Folder, 0)
	for rows.Next() {
		f, err := scanFolder(rows)
		if err != nil {
			return nil, fmt.Errorf("scan folder: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// RenameFolder updates the name field only.
func (r *FolderRepo) RenameFolder(ctx context.Context, q Querier, id uuid.UUID, name string, actorID uuid.UUID) (Folder, error) {
	const sql = `
UPDATE folders
SET name = $2,
    updated_by = $3,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING ` + folderColumns
	row := q.QueryRow(ctx, sql, id, strings.TrimSpace(name), actorID)
	f, err := scanFolder(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Folder{}, ErrNotFound
	}
	if err != nil {
		return Folder{}, fmt.Errorf("rename folder: %w", err)
	}
	return f, nil
}

// SoftDeleteFolder sets deleted_at on the folder. folder_pages rows are
// kept; the trigger ensure_folder_page_same_team prevents new links to a
// soft-deleted folder.
func (r *FolderRepo) SoftDeleteFolder(ctx context.Context, q Querier, id uuid.UUID) error {
	tag, err := q.Exec(ctx, `UPDATE folders SET deleted_at = now(), updated_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("soft-delete folder: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
