package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/microcosm-cc/bluemonday"

	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// HTMLSanitizer cleans untrusted HTML before persistence.
type HTMLSanitizer interface {
	Sanitize(in string) string
}

// NewPreviewHTMLSanitizer returns the policy used for template preview HTML.
// Built from bluemonday.UGCPolicy which strips scripts, event handlers, and
// javascript: URLs. Per docs/technical-design.md the rendered output is
// additionally sandboxed in iframes — sanitization is defense in depth.
func NewPreviewHTMLSanitizer() HTMLSanitizer {
	return bluemonday.UGCPolicy()
}

// TemplateService owns template use cases. Preview HTML is sanitized on
// every write so consumers never store unsanitized markup.
type TemplateService struct {
	pool      *pgxpool.Pool
	templates *repository.TemplateRepo
	sanitizer HTMLSanitizer
}

// NewTemplateService wires deps.
func NewTemplateService(pool *pgxpool.Pool, templates *repository.TemplateRepo, sanitizer HTMLSanitizer) *TemplateService {
	return &TemplateService{pool: pool, templates: templates, sanitizer: sanitizer}
}

// ErrTemplateNotFound is returned when no row matches a template id.
var ErrTemplateNotFound = errors.New("template not found")

// ErrTemplateSlugInUse is returned when slug uniqueness is violated.
var ErrTemplateSlugInUse = errors.New("template slug already in use")

// TemplateUpsertInput is the validated input for create/update.
type TemplateUpsertInput struct {
	CategoryID             uuid.UUID
	Slug                   string
	Name                   string
	Description            *string
	InitialPageData        json.RawMessage
	InitialPageDataVersion int
	PreviewHTML            *string
	SortOrder              *int
	IsActive               *bool
}

// TemplateListInput filters template listings.
type TemplateListInput struct {
	ForAdmin   bool
	CategoryID *uuid.UUID
}

// List returns templates. Non-admin callers see active rows only.
func (s *TemplateService) List(ctx context.Context, in TemplateListInput) ([]repository.Template, error) {
	return s.templates.List(ctx, s.pool, repository.TemplateListOptions{
		ActiveOnly: !in.ForAdmin,
		CategoryID: in.CategoryID,
	})
}

// Get returns a single template. Non-admin callers receive ErrTemplateNotFound
// for deactivated rows so they cannot inspect templates that have been
// removed from the user-facing catalog. Admin callers see everything.
func (s *TemplateService) Get(ctx context.Context, id uuid.UUID, forAdmin bool) (repository.Template, error) {
	t, err := s.templates.GetByID(ctx, s.pool, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return repository.Template{}, ErrTemplateNotFound
		}
		return repository.Template{}, fmt.Errorf("get template: %w", err)
	}
	if !forAdmin && !t.IsActive {
		return repository.Template{}, ErrTemplateNotFound
	}
	return t, nil
}

// Create inserts a template after validation and HTML sanitization.
func (s *TemplateService) Create(ctx context.Context, in TemplateUpsertInput, actorID uuid.UUID) (repository.Template, error) {
	if err := s.validate(&in); err != nil {
		return repository.Template{}, err
	}
	upsert := s.toUpsert(in)
	upsert.ActorID = &actorID
	t, err := s.templates.Create(ctx, s.pool, upsert)
	if err != nil {
		if errors.Is(err, repository.ErrUniqueViolation) {
			return repository.Template{}, ErrTemplateSlugInUse
		}
		return repository.Template{}, fmt.Errorf("create template: %w", err)
	}
	return t, nil
}

// Update mutates a template after validation and HTML sanitization.
func (s *TemplateService) Update(ctx context.Context, id uuid.UUID, in TemplateUpsertInput, actorID uuid.UUID) (repository.Template, error) {
	if err := s.validate(&in); err != nil {
		return repository.Template{}, err
	}
	upsert := s.toUpsert(in)
	upsert.ActorID = &actorID
	t, err := s.templates.Update(ctx, s.pool, id, upsert)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return repository.Template{}, ErrTemplateNotFound
		}
		if errors.Is(err, repository.ErrUniqueViolation) {
			return repository.Template{}, ErrTemplateSlugInUse
		}
		return repository.Template{}, fmt.Errorf("update template: %w", err)
	}
	return t, nil
}

// Deactivate sets is_active = false.
func (s *TemplateService) Deactivate(ctx context.Context, id uuid.UUID) error {
	if err := s.templates.Deactivate(ctx, s.pool, id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrTemplateNotFound
		}
		return fmt.Errorf("deactivate template: %w", err)
	}
	return nil
}

func (s *TemplateService) validate(in *TemplateUpsertInput) error {
	in.Slug = strings.TrimSpace(in.Slug)
	in.Name = strings.TrimSpace(in.Name)
	if in.Slug == "" || in.Name == "" {
		return ErrInvalidInput
	}
	if in.CategoryID == uuid.Nil {
		return ErrInvalidInput
	}
	// Per docs/technical-design.md, full PageData validation is gated on
	// page_data_version and lands when editor element schemas are
	// generated from code. The API surface stays permissive: we only
	// require a JSON object (not "", not null, not an array, not a number).
	trimmed := bytes.TrimSpace(in.InitialPageData)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return ErrInvalidInput
	}
	if in.InitialPageDataVersion < 1 {
		return ErrInvalidInput
	}
	if in.Description != nil {
		trimmed := strings.TrimSpace(*in.Description)
		in.Description = &trimmed
	}
	if in.PreviewHTML != nil {
		sanitized := s.sanitizer.Sanitize(*in.PreviewHTML)
		in.PreviewHTML = &sanitized
	}
	return nil
}

func (s *TemplateService) toUpsert(in TemplateUpsertInput) repository.TemplateUpsert {
	return repository.TemplateUpsert{
		CategoryID:             in.CategoryID,
		Slug:                   in.Slug,
		Name:                   in.Name,
		Description:            in.Description,
		InitialPageData:        in.InitialPageData,
		InitialPageDataVersion: in.InitialPageDataVersion,
		PreviewHTML:            in.PreviewHTML,
		SortOrder:              in.SortOrder,
		IsActive:               in.IsActive,
	}
}
