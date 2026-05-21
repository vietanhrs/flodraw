package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Page mirrors the pages table. PageData is exposed as json.RawMessage so
// the repository does not have to know the editor schema.
type Page struct {
	ID              uuid.UUID
	TeamID          uuid.UUID
	TemplateID      *uuid.UUID
	Title           string
	PageData        json.RawMessage
	PageDataVersion int
	PreviewHTML     *string
	PublishedSlug   *string
	PublishedAt     *time.Time
	CreatedBy       uuid.UUID
	UpdatedBy       uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
	DeletedAt       *time.Time
}

// PageRepo persists rows in the pages table and folder_pages link table.
type PageRepo struct{}

// NewPageRepo builds a stateless PageRepo.
func NewPageRepo() *PageRepo { return &PageRepo{} }

const pageColumns = `
id, team_id, template_id, title, page_data, page_data_version, preview_html,
published_slug, published_at, created_by, updated_by, created_at, updated_at, deleted_at`

func scanPage(row pgx.Row) (Page, error) {
	var p Page
	if err := row.Scan(
		&p.ID, &p.TeamID, &p.TemplateID, &p.Title, &p.PageData, &p.PageDataVersion, &p.PreviewHTML,
		&p.PublishedSlug, &p.PublishedAt, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt, &p.DeletedAt,
	); err != nil {
		return Page{}, err
	}
	return p, nil
}

// CreatePageInput is the field set for inserts.
type CreatePageInput struct {
	TeamID          uuid.UUID
	TemplateID      *uuid.UUID
	Title           string
	PageData        json.RawMessage
	PageDataVersion int
	CreatedBy       uuid.UUID
}

// CreatePage inserts a new page row. updated_by is set to created_by per
// docs/technical-design.md so list views can always render "updated by whom".
func (r *PageRepo) CreatePage(ctx context.Context, q Querier, in CreatePageInput) (Page, error) {
	const sql = `
INSERT INTO pages (team_id, template_id, title, page_data, page_data_version, created_by, updated_by)
VALUES ($1, $2, $3, $4, $5, $6, $6)
RETURNING ` + pageColumns
	row := q.QueryRow(ctx, sql, in.TeamID, in.TemplateID, in.Title, in.PageData, in.PageDataVersion, in.CreatedBy)
	p, err := scanPage(row)
	if err != nil {
		return Page{}, fmt.Errorf("insert page: %w", err)
	}
	return p, nil
}

// GetPageByID returns a single page. Includes soft-deleted rows; the service
// layer decides whether to expose them.
func (r *PageRepo) GetPageByID(ctx context.Context, q Querier, id uuid.UUID) (Page, error) {
	row := q.QueryRow(ctx, `SELECT `+pageColumns+` FROM pages WHERE id = $1`, id)
	p, err := scanPage(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Page{}, ErrNotFound
	}
	if err != nil {
		return Page{}, fmt.Errorf("select page: %w", err)
	}
	return p, nil
}

// LockPageByID acquires a row-level lock on the active page and returns its
// current state. Used to serialise writers that allocate the next
// page_versions.version_number (publish, explicit save with pageData), which
// would otherwise race on MAX(version_number)+1 and surface as a unique
// violation. Must be called inside a transaction; ErrNotFound when the page
// is missing or soft-deleted.
func (r *PageRepo) LockPageByID(ctx context.Context, q Querier, id uuid.UUID) (Page, error) {
	row := q.QueryRow(ctx, `SELECT `+pageColumns+` FROM pages WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id)
	p, err := scanPage(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Page{}, ErrNotFound
	}
	if err != nil {
		return Page{}, fmt.Errorf("lock page: %w", err)
	}
	return p, nil
}

// GetPublicPageBySlug returns the currently published page with the given
// slug. ErrNotFound if no such active publication exists.
func (r *PageRepo) GetPublicPageBySlug(ctx context.Context, q Querier, slug string) (Page, error) {
	const sql = `SELECT ` + pageColumns + `
FROM pages
WHERE published_slug = $1 AND published_at IS NOT NULL AND deleted_at IS NULL`
	row := q.QueryRow(ctx, sql, slug)
	p, err := scanPage(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Page{}, ErrNotFound
	}
	if err != nil {
		return Page{}, fmt.Errorf("select public page: %w", err)
	}
	return p, nil
}

// ListPagesOptions filters list queries.
type ListPagesOptions struct {
	UserID    uuid.UUID  // pages restricted to teams the user belongs to
	TeamID    *uuid.UUID // optional single-team filter
	FolderID  *uuid.UUID // optional folder filter via folder_pages
	Published *bool      // optional published-only / unpublished-only
	Query     string     // optional ILIKE on title
}

// ListPages returns non-deleted pages visible to the user, applying optional
// filters. Sorted by pages.updated_at DESC.
func (r *PageRepo) ListPages(ctx context.Context, q Querier, opts ListPagesOptions) ([]Page, error) {
	args := []any{opts.UserID}
	sql := `
SELECT ` + pageColumns + ` FROM pages
WHERE pages.deleted_at IS NULL
  AND pages.team_id IN (SELECT team_id FROM team_members WHERE user_id = $1)`

	if opts.TeamID != nil {
		args = append(args, *opts.TeamID)
		sql += fmt.Sprintf(" AND pages.team_id = $%d", len(args))
	}
	if opts.FolderID != nil {
		args = append(args, *opts.FolderID)
		// Join folders so a soft-deleted folder doesn't leak its
		// membership; deleting a folder is supposed to hide its
		// contents per docs/technical-design.md L341.
		sql += fmt.Sprintf(` AND pages.id IN (
			SELECT fp.page_id FROM folder_pages fp
			JOIN folders f ON f.id = fp.folder_id
			WHERE fp.folder_id = $%d AND f.deleted_at IS NULL
		)`, len(args))
	}
	if opts.Published != nil {
		if *opts.Published {
			sql += " AND pages.published_at IS NOT NULL"
		} else {
			sql += " AND pages.published_at IS NULL"
		}
	}
	if trimmed := strings.TrimSpace(opts.Query); trimmed != "" {
		args = append(args, "%"+trimmed+"%")
		sql += fmt.Sprintf(" AND pages.title ILIKE $%d", len(args))
	}
	sql += " ORDER BY pages.updated_at DESC"

	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list pages: %w", err)
	}
	defer rows.Close()

	out := make([]Page, 0)
	for rows.Next() {
		p, err := scanPage(rows)
		if err != nil {
			return nil, fmt.Errorf("scan page: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pages: %w", err)
	}
	return out, nil
}

// FolderIDsByPage returns the folder ids each page belongs to, filtered to
// active (non-soft-deleted) folders. Used to populate PageSummary.folderIds
// without N+1 queries. folder_pages rows for soft-deleted folders are
// intentionally retained — see docs/technical-design.md L341 — so the join
// is required.
func (r *PageRepo) FolderIDsByPage(ctx context.Context, q Querier, pageIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	out := make(map[uuid.UUID][]uuid.UUID, len(pageIDs))
	if len(pageIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx,
		`SELECT fp.page_id, fp.folder_id
		 FROM folder_pages fp
		 JOIN folders f ON f.id = fp.folder_id
		 WHERE fp.page_id = ANY($1) AND f.deleted_at IS NULL`,
		pageIDs)
	if err != nil {
		return nil, fmt.Errorf("list folder linkage: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var pid, fid uuid.UUID
		if err := rows.Scan(&pid, &fid); err != nil {
			return nil, fmt.Errorf("scan folder linkage: %w", err)
		}
		out[pid] = append(out[pid], fid)
	}
	return out, rows.Err()
}

// UpdatePageInput holds fields for PATCH. Pointer fields are nil-aware:
// missing fields leave the column untouched.
type UpdatePageInput struct {
	Title           *string
	PageData        json.RawMessage
	PageDataVersion *int
	UpdatedBy       uuid.UUID
}

// UpdatePage applies a partial update. PATCH semantics: only provided
// fields change. PageData and PageDataVersion must be provided together.
func (r *PageRepo) UpdatePage(ctx context.Context, q Querier, id uuid.UUID, in UpdatePageInput) (Page, error) {
	const sql = `
UPDATE pages
SET title = COALESCE($2, title),
    page_data = COALESCE($3, page_data),
    page_data_version = COALESCE($4, page_data_version),
    updated_by = $5,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING ` + pageColumns
	row := q.QueryRow(ctx, sql, id, in.Title, in.PageData, in.PageDataVersion, in.UpdatedBy)
	p, err := scanPage(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Page{}, ErrNotFound
	}
	if err != nil {
		return Page{}, fmt.Errorf("update page: %w", err)
	}
	return p, nil
}

// ProjectPageSnapshot stores the canonical page_data projection produced by
// publish after it has appended the matching CRDT update. Direct PATCH writes
// are blocked once CRDT data exists, so publish needs this internal projection
// path to snapshot the current editor content.
func (r *PageRepo) ProjectPageSnapshot(ctx context.Context, q Querier, id uuid.UUID, updatedBy uuid.UUID, pageData json.RawMessage, previewHTML *string) (Page, error) {
	const sql = `
UPDATE pages
SET page_data = $2,
    page_data_version = page_data_version + 1,
    preview_html = COALESCE($3, preview_html),
    updated_by = $4,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL`
	row := q.QueryRow(ctx, sql+` RETURNING `+pageColumns, id, pageData, previewHTML, updatedBy)
	p, err := scanPage(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Page{}, ErrNotFound
	}
	if err != nil {
		return Page{}, fmt.Errorf("project page snapshot: %w", err)
	}
	return p, nil
}

// SoftDeletePage sets deleted_at on the page; no row removal.
func (r *PageRepo) SoftDeletePage(ctx context.Context, q Querier, id uuid.UUID) error {
	tag, err := q.Exec(ctx, `UPDATE pages SET deleted_at = now(), updated_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("soft-delete page: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetPublication writes published_at and published_slug atomically.
// publishedAt nil clears the publication (unpublish); published_slug is
// retained as the preferred republish slug per docs/technical-design.md.
func (r *PageRepo) SetPublication(ctx context.Context, q Querier, id uuid.UUID, slug *string, publishedAt *time.Time, updatedBy uuid.UUID) (Page, error) {
	const sql = `
UPDATE pages
SET published_slug = COALESCE($2, published_slug),
    published_at = $3,
    updated_by = $4,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING ` + pageColumns
	row := q.QueryRow(ctx, sql, id, slug, publishedAt, updatedBy)
	p, err := scanPage(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Page{}, ErrNotFound
	}
	if err != nil {
		if isUniqueViolation(err) {
			return Page{}, ErrUniqueViolation
		}
		return Page{}, fmt.Errorf("set page publication: %w", err)
	}
	return p, nil
}

// AddPageToFolder inserts a folder_pages row. ON CONFLICT DO NOTHING keeps
// re-adds idempotent.
func (r *PageRepo) AddPageToFolder(ctx context.Context, q Querier, folderID, pageID, addedBy uuid.UUID) error {
	_, err := q.Exec(ctx,
		`INSERT INTO folder_pages (folder_id, page_id, added_by) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		folderID, pageID, addedBy)
	if err != nil {
		return fmt.Errorf("insert folder_pages: %w", err)
	}
	return nil
}

// RemovePageFromFolder is idempotent; returns nil whether or not a row was
// matched.
func (r *PageRepo) RemovePageFromFolder(ctx context.Context, q Querier, folderID, pageID uuid.UUID) error {
	_, err := q.Exec(ctx, `DELETE FROM folder_pages WHERE folder_id = $1 AND page_id = $2`, folderID, pageID)
	if err != nil {
		return fmt.Errorf("delete folder_pages: %w", err)
	}
	return nil
}
