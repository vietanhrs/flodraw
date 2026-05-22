package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
)

// PageVersionRepo persists rows in page_versions. Each row is a saved
// snapshot of page_data at a point in time (explicit save or publish).
type PageVersionRepo struct{}

// NewPageVersionRepo builds a stateless PageVersionRepo.
func NewPageVersionRepo() *PageVersionRepo { return &PageVersionRepo{} }

// SnapshotInput holds the fields written to page_versions.
type SnapshotInput struct {
	PageID          uuid.UUID
	PageData        json.RawMessage
	PageDataVersion int
	CreatedBy       uuid.UUID
}

// Snapshot inserts a new row using the next monotonic version_number for
// the page. Returns the new version_number.
//
// CONCURRENCY CONTRACT: the caller MUST hold a row-level lock on the
// page (via PageRepo.LockPageByID inside the same transaction) before
// invoking Snapshot. The MAX(version_number)+1 read is not atomic with
// the INSERT, so two callers that race here both compute the same MAX
// and the second INSERT trips the (page_id, version_number) unique
// constraint as a 500. The lock serializes version-number allocation
// across PublishPage and UpdatePage; without it the race is open
// whenever no realtime room is active for the page.
//
// A schema-level fix (a per-page BIGSERIAL via an extra sequences
// table) would remove the lock requirement entirely. Out of scope
// here because the lock is cheap (only writers contend) and the
// invariant lives in a single repo method.
func (r *PageVersionRepo) Snapshot(ctx context.Context, q Querier, in SnapshotInput) (int64, error) {
	const sql = `
INSERT INTO page_versions (page_id, version_number, page_data, page_data_version, created_by)
VALUES (
    $1,
    COALESCE((SELECT MAX(version_number) FROM page_versions WHERE page_id = $1), 0) + 1,
    $2, $3, $4
)
RETURNING version_number`
	var versionNumber int64
	row := q.QueryRow(ctx, sql, in.PageID, in.PageData, in.PageDataVersion, in.CreatedBy)
	if err := row.Scan(&versionNumber); err != nil {
		return 0, fmt.Errorf("insert page_version: %w", err)
	}
	return versionNumber, nil
}
