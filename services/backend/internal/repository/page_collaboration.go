package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CollaborationState mirrors the page_collaboration_states row. State is the
// compacted CRDT document; StateVersion is the max page_collaboration_updates.id
// included in the compaction.
type CollaborationState struct {
	PageID       uuid.UUID
	Provider     string
	State        []byte
	StateVersion int64
	UpdatedAt    time.Time
}

// CollaborationUpdate mirrors the page_collaboration_updates row.
type CollaborationUpdate struct {
	ID         int64
	PageID     uuid.UUID
	UserID     uuid.UUID
	Provider   string
	UpdateData []byte
	CreatedAt  time.Time
}

// PageCollaborationRepo persists realtime collaboration data: the append-only
// page_collaboration_updates log and the compacted page_collaboration_states
// snapshot row, per docs/technical-design.md "Snapshot lifecycle".
type PageCollaborationRepo struct{}

// NewPageCollaborationRepo builds a stateless repo.
func NewPageCollaborationRepo() *PageCollaborationRepo { return &PageCollaborationRepo{} }

// GetState returns the compacted CRDT state for the page, or ErrNotFound if
// no compaction has run yet (state_version defaults to 0 on first write).
func (r *PageCollaborationRepo) GetState(ctx context.Context, q Querier, pageID uuid.UUID) (CollaborationState, error) {
	const sql = `
SELECT page_id, provider, state, state_version, updated_at
FROM page_collaboration_states
WHERE page_id = $1`
	var s CollaborationState
	row := q.QueryRow(ctx, sql, pageID)
	if err := row.Scan(&s.PageID, &s.Provider, &s.State, &s.StateVersion, &s.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CollaborationState{}, ErrNotFound
		}
		return CollaborationState{}, fmt.Errorf("select page_collaboration_states: %w", err)
	}
	return s, nil
}

// AppendUpdate inserts a CRDT update row and returns the resulting record
// (with assigned id and created_at). Updates are immutable.
func (r *PageCollaborationRepo) AppendUpdate(ctx context.Context, q Querier, pageID, userID uuid.UUID, provider string, data []byte) (CollaborationUpdate, error) {
	const sql = `
INSERT INTO page_collaboration_updates (page_id, user_id, provider, update_data)
VALUES ($1, $2, $3, $4)
RETURNING id, page_id, user_id, provider, update_data, created_at`
	var u CollaborationUpdate
	row := q.QueryRow(ctx, sql, pageID, userID, provider, data)
	if err := row.Scan(&u.ID, &u.PageID, &u.UserID, &u.Provider, &u.UpdateData, &u.CreatedAt); err != nil {
		return CollaborationUpdate{}, fmt.Errorf("insert page_collaboration_updates: %w", err)
	}
	return u, nil
}

// ListUpdatesAfter returns up to `limit` updates with id strictly greater
// than minID, ordered by id ascending. Used during join replay so a fresh
// client can catch up from the compacted state_version to head. limit
// MUST be positive; callers that want to drain everything should loop:
//
//	minID := stateVersion
//	for {
//	    batch, err := repo.ListUpdatesAfter(ctx, q, pageID, minID, batchSize)
//	    if err != nil || len(batch) == 0 { break }
//	    // … process …
//	    if len(batch) < batchSize { break }
//	    minID = batch[len(batch)-1].ID
//	}
//
// Bounding the result set prevents an unbounded heap blow-up on a page
// that has accumulated a very large update log before a compactor exists.
func (r *PageCollaborationRepo) ListUpdatesAfter(ctx context.Context, q Querier, pageID uuid.UUID, minID int64, limit int) ([]CollaborationUpdate, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("list page_collaboration_updates: limit must be positive, got %d", limit)
	}
	const sql = `
SELECT id, page_id, user_id, provider, update_data, created_at
FROM page_collaboration_updates
WHERE page_id = $1 AND id > $2
ORDER BY id ASC
LIMIT $3`
	rows, err := q.Query(ctx, sql, pageID, minID, limit)
	if err != nil {
		return nil, fmt.Errorf("list page_collaboration_updates: %w", err)
	}
	defer rows.Close()
	out := make([]CollaborationUpdate, 0, limit)
	for rows.Next() {
		var u CollaborationUpdate
		if err := rows.Scan(&u.ID, &u.PageID, &u.UserID, &u.Provider, &u.UpdateData, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan page_collaboration_updates: %w", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate page_collaboration_updates: %w", err)
	}
	return out, nil
}

// HasAnyData reports whether the page has any persisted CRDT data — either a
// compacted state row or at least one update. Used by PATCH /v1/pages/{id} to
// return 409 when the page has graduated to CRDT collaboration, per
// docs/technical-design.md L140: "Once a page has an active CRDT room or
// persisted CRDT state, direct PATCH pageData must return 409".
func (r *PageCollaborationRepo) HasAnyData(ctx context.Context, q Querier, pageID uuid.UUID) (bool, error) {
	const sql = `
SELECT
  EXISTS (SELECT 1 FROM page_collaboration_states  WHERE page_id = $1)
  OR
  EXISTS (SELECT 1 FROM page_collaboration_updates WHERE page_id = $1)`
	var exists bool
	if err := q.QueryRow(ctx, sql, pageID).Scan(&exists); err != nil {
		return false, fmt.Errorf("check page_collaboration data: %w", err)
	}
	return exists, nil
}
