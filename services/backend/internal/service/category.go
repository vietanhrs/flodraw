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

// CategoryService owns category use cases — user-facing list reads and admin
// CRUD. Per docs/technical-design.md "DELETE means deactivate"; hard delete
// is intentionally out of scope.
type CategoryService struct {
	pool       *pgxpool.Pool
	categories *repository.CategoryRepo
}

// NewCategoryService wires deps.
func NewCategoryService(pool *pgxpool.Pool, categories *repository.CategoryRepo) *CategoryService {
	return &CategoryService{pool: pool, categories: categories}
}

// ErrCategoryNotFound is returned when no row matches a category id.
var ErrCategoryNotFound = errors.New("category not found")

// ErrCategorySlugInUse is returned when slug uniqueness is violated.
var ErrCategorySlugInUse = errors.New("category slug already in use")

// CategoryUpsertInput is the validated input for create/update.
type CategoryUpsertInput struct {
	Slug      string
	Name      string
	SortOrder *int
	IsActive  *bool
}

// List returns categories. If forAdmin is false the result is filtered to
// active rows only.
func (s *CategoryService) List(ctx context.Context, forAdmin bool) ([]repository.Category, error) {
	return s.categories.List(ctx, s.pool, !forAdmin)
}

// Create inserts a category after trimming and validating string fields.
func (s *CategoryService) Create(ctx context.Context, in CategoryUpsertInput) (repository.Category, error) {
	in.Slug, in.Name = strings.TrimSpace(in.Slug), strings.TrimSpace(in.Name)
	if in.Slug == "" || in.Name == "" {
		return repository.Category{}, ErrInvalidInput
	}
	cat, err := s.categories.Create(ctx, s.pool, repository.CategoryUpsert{
		Slug: in.Slug, Name: in.Name, SortOrder: in.SortOrder, IsActive: in.IsActive,
	})
	if err != nil {
		if errors.Is(err, repository.ErrUniqueViolation) {
			return repository.Category{}, ErrCategorySlugInUse
		}
		return repository.Category{}, fmt.Errorf("create category: %w", err)
	}
	return cat, nil
}

// Update mutates the category.
func (s *CategoryService) Update(ctx context.Context, id uuid.UUID, in CategoryUpsertInput) (repository.Category, error) {
	in.Slug, in.Name = strings.TrimSpace(in.Slug), strings.TrimSpace(in.Name)
	if in.Slug == "" || in.Name == "" {
		return repository.Category{}, ErrInvalidInput
	}
	cat, err := s.categories.Update(ctx, s.pool, id, repository.CategoryUpsert{
		Slug: in.Slug, Name: in.Name, SortOrder: in.SortOrder, IsActive: in.IsActive,
	})
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return repository.Category{}, ErrCategoryNotFound
		}
		if errors.Is(err, repository.ErrUniqueViolation) {
			return repository.Category{}, ErrCategorySlugInUse
		}
		return repository.Category{}, fmt.Errorf("update category: %w", err)
	}
	return cat, nil
}

// Deactivate sets the row inactive.
func (s *CategoryService) Deactivate(ctx context.Context, id uuid.UUID) error {
	if err := s.categories.Deactivate(ctx, s.pool, id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrCategoryNotFound
		}
		return fmt.Errorf("deactivate category: %w", err)
	}
	return nil
}
