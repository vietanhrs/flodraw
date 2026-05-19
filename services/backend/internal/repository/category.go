package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Category mirrors the categories table.
type Category struct {
	ID        uuid.UUID
	Slug      string
	Name      string
	SortOrder int
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CategoryUpsert is the field set accepted by Create and Update. SortOrder
// and IsActive are pointers so callers can omit them on PATCH (leaving the
// stored value untouched) versus explicitly setting them to zero/false.
type CategoryUpsert struct {
	Slug      string
	Name      string
	SortOrder *int
	IsActive  *bool
}

// CategoryRepo persists rows in the categories table.
type CategoryRepo struct{}

// NewCategoryRepo builds a stateless CategoryRepo.
func NewCategoryRepo() *CategoryRepo { return &CategoryRepo{} }

const categoryColumns = `id, slug, name, sort_order, is_active, created_at, updated_at`

func scanCategory(row pgx.Row) (Category, error) {
	var c Category
	if err := row.Scan(&c.ID, &c.Slug, &c.Name, &c.SortOrder, &c.IsActive, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return Category{}, err
	}
	return c, nil
}

// List returns categories ordered by (is_active DESC, sort_order ASC, name ASC).
// If activeOnly is true, only is_active=true rows are returned.
func (r *CategoryRepo) List(ctx context.Context, q Querier, activeOnly bool) ([]Category, error) {
	sql := `SELECT ` + categoryColumns + ` FROM categories`
	if activeOnly {
		sql += ` WHERE is_active = true`
	}
	sql += ` ORDER BY is_active DESC, sort_order ASC, name ASC`
	rows, err := q.Query(ctx, sql)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()

	out := make([]Category, 0)
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate categories: %w", err)
	}
	return out, nil
}

// GetByID returns a single category.
func (r *CategoryRepo) GetByID(ctx context.Context, q Querier, id uuid.UUID) (Category, error) {
	row := q.QueryRow(ctx, `SELECT `+categoryColumns+` FROM categories WHERE id = $1`, id)
	c, err := scanCategory(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Category{}, ErrNotFound
	}
	if err != nil {
		return Category{}, fmt.Errorf("select category: %w", err)
	}
	return c, nil
}

// Create inserts a new category. Missing optional fields use schema defaults.
func (r *CategoryRepo) Create(ctx context.Context, q Querier, in CategoryUpsert) (Category, error) {
	sortOrder := 0
	if in.SortOrder != nil {
		sortOrder = *in.SortOrder
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	const sql = `
INSERT INTO categories (slug, name, sort_order, is_active)
VALUES ($1, $2, $3, $4)
RETURNING ` + categoryColumns
	row := q.QueryRow(ctx, sql, in.Slug, in.Name, sortOrder, isActive)
	c, err := scanCategory(row)
	if err != nil {
		if isUniqueViolation(err) {
			return Category{}, ErrUniqueViolation
		}
		return Category{}, fmt.Errorf("insert category: %w", err)
	}
	return c, nil
}

// Update mutates a category in place. PATCH semantics: only fields present
// on the input are written; missing optional fields keep their stored value.
func (r *CategoryRepo) Update(ctx context.Context, q Querier, id uuid.UUID, in CategoryUpsert) (Category, error) {
	const sql = `
UPDATE categories
SET slug = $2,
    name = $3,
    sort_order = COALESCE($4, sort_order),
    is_active  = COALESCE($5, is_active),
    updated_at = now()
WHERE id = $1
RETURNING ` + categoryColumns
	row := q.QueryRow(ctx, sql, id, in.Slug, in.Name, in.SortOrder, in.IsActive)
	c, err := scanCategory(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Category{}, ErrNotFound
	}
	if err != nil {
		if isUniqueViolation(err) {
			return Category{}, ErrUniqueViolation
		}
		return Category{}, fmt.Errorf("update category: %w", err)
	}
	return c, nil
}

// Deactivate sets is_active = false. Hard delete is deliberately out of
// scope per docs/technical-design.md.
func (r *CategoryRepo) Deactivate(ctx context.Context, q Querier, id uuid.UUID) error {
	tag, err := q.Exec(ctx, `UPDATE categories SET is_active = false, updated_at = now() WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deactivate category: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
