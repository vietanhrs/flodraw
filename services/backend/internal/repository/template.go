package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Template mirrors the templates table. InitialPageData is exposed as
// json.RawMessage so the repository does not need to know the editor schema.
type Template struct {
	ID                     uuid.UUID
	CategoryID             uuid.UUID
	Slug                   string
	Name                   string
	Description            *string
	InitialPageData        json.RawMessage
	InitialPageDataVersion int
	PreviewHTML            *string
	SortOrder              int
	IsActive               bool
	CreatedBy              *uuid.UUID
	UpdatedBy              *uuid.UUID
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

// TemplateUpsert is the field set accepted by Create and Update.
type TemplateUpsert struct {
	CategoryID             uuid.UUID
	Slug                   string
	Name                   string
	Description            *string
	InitialPageData        json.RawMessage
	InitialPageDataVersion int
	PreviewHTML            *string
	SortOrder              *int
	IsActive               *bool
	ActorID                *uuid.UUID // user performing the create/update; written to created_by/updated_by
}

// TemplateListOptions filters template listings.
type TemplateListOptions struct {
	ActiveOnly bool
	CategoryID *uuid.UUID
}

// TemplateRepo persists rows in the templates table.
type TemplateRepo struct{}

// NewTemplateRepo builds a stateless TemplateRepo.
func NewTemplateRepo() *TemplateRepo { return &TemplateRepo{} }

const templateColumns = `
id, category_id, slug, name, description,
initial_page_data, initial_page_data_version, preview_html,
sort_order, is_active, created_by, updated_by, created_at, updated_at`

func scanTemplate(row pgx.Row) (Template, error) {
	var t Template
	if err := row.Scan(
		&t.ID, &t.CategoryID, &t.Slug, &t.Name, &t.Description,
		&t.InitialPageData, &t.InitialPageDataVersion, &t.PreviewHTML,
		&t.SortOrder, &t.IsActive, &t.CreatedBy, &t.UpdatedBy, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return Template{}, err
	}
	return t, nil
}

// List returns templates with optional active and category filters.
// Sorted by (sort_order ASC, name ASC).
func (r *TemplateRepo) List(ctx context.Context, q Querier, opts TemplateListOptions) ([]Template, error) {
	args := make([]any, 0, 2)
	clauses := make([]string, 0, 2)
	if opts.ActiveOnly {
		clauses = append(clauses, "is_active = true")
	}
	if opts.CategoryID != nil {
		args = append(args, *opts.CategoryID)
		clauses = append(clauses, fmt.Sprintf("category_id = $%d", len(args)))
	}
	where := ""
	if len(clauses) > 0 {
		where = " WHERE "
		for i, c := range clauses {
			if i > 0 {
				where += " AND "
			}
			where += c
		}
	}
	sql := `SELECT ` + templateColumns + ` FROM templates` + where +
		` ORDER BY sort_order ASC, name ASC`

	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list templates: %w", err)
	}
	defer rows.Close()

	out := make([]Template, 0)
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, fmt.Errorf("scan template: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate templates: %w", err)
	}
	return out, nil
}

// GetByID returns a single template.
func (r *TemplateRepo) GetByID(ctx context.Context, q Querier, id uuid.UUID) (Template, error) {
	row := q.QueryRow(ctx, `SELECT `+templateColumns+` FROM templates WHERE id = $1`, id)
	t, err := scanTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Template{}, ErrNotFound
	}
	if err != nil {
		return Template{}, fmt.Errorf("select template: %w", err)
	}
	return t, nil
}

// Create inserts a new template.
func (r *TemplateRepo) Create(ctx context.Context, q Querier, in TemplateUpsert) (Template, error) {
	sortOrder := 0
	if in.SortOrder != nil {
		sortOrder = *in.SortOrder
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	const sql = `
INSERT INTO templates (
    category_id, slug, name, description,
    initial_page_data, initial_page_data_version, preview_html,
    sort_order, is_active, created_by, updated_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
RETURNING ` + templateColumns
	row := q.QueryRow(ctx, sql,
		in.CategoryID, in.Slug, in.Name, in.Description,
		in.InitialPageData, in.InitialPageDataVersion, in.PreviewHTML,
		sortOrder, isActive, in.ActorID,
	)
	t, err := scanTemplate(row)
	if err != nil {
		if isUniqueViolation(err) {
			return Template{}, ErrUniqueViolation
		}
		return Template{}, fmt.Errorf("insert template: %w", err)
	}
	return t, nil
}

// Update mutates a template in place using PATCH semantics for optional
// fields (description, previewHtml, sortOrder, isActive).
func (r *TemplateRepo) Update(ctx context.Context, q Querier, id uuid.UUID, in TemplateUpsert) (Template, error) {
	const sql = `
UPDATE templates
SET category_id = $2,
    slug = $3,
    name = $4,
    description = $5,
    initial_page_data = $6,
    initial_page_data_version = $7,
    preview_html = $8,
    sort_order = COALESCE($9, sort_order),
    is_active  = COALESCE($10, is_active),
    updated_by = $11,
    updated_at = now()
WHERE id = $1
RETURNING ` + templateColumns
	row := q.QueryRow(ctx, sql,
		id, in.CategoryID, in.Slug, in.Name, in.Description,
		in.InitialPageData, in.InitialPageDataVersion, in.PreviewHTML,
		in.SortOrder, in.IsActive, in.ActorID,
	)
	t, err := scanTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Template{}, ErrNotFound
	}
	if err != nil {
		if isUniqueViolation(err) {
			return Template{}, ErrUniqueViolation
		}
		return Template{}, fmt.Errorf("update template: %w", err)
	}
	return t, nil
}

// Deactivate sets is_active = false on the template.
func (r *TemplateRepo) Deactivate(ctx context.Context, q Querier, id uuid.UUID) error {
	tag, err := q.Exec(ctx, `UPDATE templates SET is_active = false, updated_at = now() WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deactivate template: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
