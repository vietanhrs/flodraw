package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// PagePublishEventRepo persists rows in page_publish_events.
type PagePublishEventRepo struct{}

// NewPagePublishEventRepo builds a stateless PagePublishEventRepo.
func NewPagePublishEventRepo() *PagePublishEventRepo { return &PagePublishEventRepo{} }

// PublishEventInput holds the fields written to page_publish_events.
type PublishEventInput struct {
	PageID    uuid.UUID
	EventType string // "publish" | "unpublish"
	Slug      *string
	CreatedBy uuid.UUID
}

// Record inserts a new publish event row.
func (r *PagePublishEventRepo) Record(ctx context.Context, q Querier, in PublishEventInput) error {
	const sql = `INSERT INTO page_publish_events (page_id, event_type, slug, created_by) VALUES ($1, $2, $3, $4)`
	if _, err := q.Exec(ctx, sql, in.PageID, in.EventType, in.Slug, in.CreatedBy); err != nil {
		return fmt.Errorf("insert page_publish_event: %w", err)
	}
	return nil
}
