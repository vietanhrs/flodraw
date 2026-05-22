package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vietanhrs/flodraw/services/backend/internal/config"
	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
)

// DefaultPageTitle is the title applied when CreatePage omits one (per
// docs/technical-design.md L204).
const DefaultPageTitle = "Untitled page"

const crdtProviderYJS = "yjs"

// emptyPageDataSkeleton is the blank PageData used when neither a template
// nor an explicit pageData payload is provided.
var emptyPageDataSkeleton = json.RawMessage(`{"backgroundColor":"#ffffff","paddingX":0,"paddingY":0,"rows":[]}`)

// RealtimeProbe lets the page service ask whether a realtime room is
// currently active for a page without taking a hard dependency on the
// realtime package. The hub satisfies this interface; tests can stub it.
type RealtimeProbe interface {
	IsRoomActive(pageID uuid.UUID) bool
}

// noRealtime is the default RealtimeProbe used when the service is wired
// without an active hub (e.g. CLI tools, some tests). It reports no room.
type noRealtime struct{}

// IsRoomActive always returns false for noRealtime.
func (noRealtime) IsRoomActive(uuid.UUID) bool { return false }

// Compile-time check: noRealtime must satisfy RealtimeProbe so a future
// rename of IsRoomActive fails the build instead of being caught at
// startup via DI wiring.
var _ RealtimeProbe = noRealtime{}

// PageAccess is the projection returned by ResolvePageAccess for the
// realtime upgrade handler: the team role of the caller for this page.
type PageAccess struct {
	PageID uuid.UUID
	TeamID uuid.UUID
	Role   string
}

// realtimeProbeHolder boxes the RealtimeProbe interface so atomic.Pointer
// can publish swaps without the type-stability constraint of atomic.Value.
// Same pattern as realtime.frameObserverHolder.
type realtimeProbeHolder struct {
	p RealtimeProbe
}

// PageService owns page use cases: create/list/get/update/delete/duplicate,
// publish/unpublish, and folder linkage. Authorization is enforced at every
// entry point against team_members.
type PageService struct {
	cfg           *config.Config
	logger        *slog.Logger
	pool          *pgxpool.Pool
	pages         *repository.PageRepo
	folders       *repository.FolderRepo
	pageVersions  *repository.PageVersionRepo
	publishEvents *repository.PagePublishEventRepo
	templates     *repository.TemplateRepo
	users         *repository.UserRepo
	teams         *repository.TeamRepo
	collaboration *repository.PageCollaborationRepo
	// realtime is the realtime-room probe wired in via SetRealtimeProbe.
	// Held as an atomic.Pointer so the cycle-breaking late binding from
	// the DI graph is runtime-safe even if a setter ever fires after the
	// service is already handling requests. UpdatePage reads it on every
	// pageData PATCH; the load is lock-free.
	realtime atomic.Pointer[realtimeProbeHolder]
}

// NewPageService wires deps. collaboration may be nil during early bring-up
// (it is required once the realtime endpoint ships); a nil value disables
// the persisted-CRDT 409 gate but UpdatePage still works for title-only
// PATCH calls.
func NewPageService(
	cfg *config.Config,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	pages *repository.PageRepo,
	folders *repository.FolderRepo,
	pageVersions *repository.PageVersionRepo,
	publishEvents *repository.PagePublishEventRepo,
	templates *repository.TemplateRepo,
	users *repository.UserRepo,
	teams *repository.TeamRepo,
	collaboration *repository.PageCollaborationRepo,
) *PageService {
	s := &PageService{
		cfg: cfg, logger: logger, pool: pool,
		pages: pages, folders: folders, pageVersions: pageVersions,
		publishEvents: publishEvents, templates: templates, users: users, teams: teams,
		collaboration: collaboration,
	}
	// Seed the probe with the no-op so callers never have to nil-check.
	// SetRealtimeProbe replaces this once the hub exists.
	s.realtime.Store(&realtimeProbeHolder{p: noRealtime{}})
	return s
}

// SetRealtimeProbe installs the realtime hub so PATCH pageData can return
// 409 when a room is currently live for the page. Safe to call before or
// after the service is serving requests — the probe is stored atomically,
// and a nil argument falls back to the no-op so the field is never nil.
func (s *PageService) SetRealtimeProbe(p RealtimeProbe) {
	if p == nil {
		s.realtime.Store(&realtimeProbeHolder{p: noRealtime{}})
		return
	}
	s.realtime.Store(&realtimeProbeHolder{p: p})
}

// realtimeProbe loads the active probe. Always non-nil thanks to the
// noRealtime{} seed in NewPageService.
func (s *PageService) realtimeProbe() RealtimeProbe {
	return s.realtime.Load().p
}

// ResolvePageAccess loads a page, ensures it is active, and returns the
// caller's team role. Used by the realtime WebSocket handler to authorize
// the upgrade and decide whether the connection may produce updates, and
// by the periodic reauth loop to detect access revocation. Viewers receive
// their role; the realtime layer rejects them so the service stays role-
// agnostic.
func (s *PageService) ResolvePageAccess(ctx context.Context, pageID, actorID uuid.UUID) (PageAccess, error) {
	page, err := s.pages.GetPageByID(ctx, s.pool, pageID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return PageAccess{}, ErrPageNotFound
		}
		return PageAccess{}, fmt.Errorf("load page %s: %w", pageID, err)
	}
	if !pageActive(page) {
		return PageAccess{}, ErrPageNotFound
	}
	role, err := s.teams.GetMembership(ctx, s.pool, page.TeamID, actorID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return PageAccess{}, ErrForbidden
		}
		return PageAccess{}, fmt.Errorf("check team membership: %w", err)
	}
	return PageAccess{PageID: page.ID, TeamID: page.TeamID, Role: role}, nil
}

// PageWithMeta bundles a page row with its folder ids and resolved
// creator/updater users for response rendering.
type PageWithMeta struct {
	Page      repository.Page
	FolderIDs []uuid.UUID
	CreatedBy repository.User
	UpdatedBy repository.User
}

// CreatePageInput is the validated input for CreatePage.
type CreatePageInput struct {
	TeamID          uuid.UUID
	TemplateID      *uuid.UUID
	Title           *string
	PageData        json.RawMessage
	PageDataVersion *int
	FolderIDs       []uuid.UUID
}

// CreatePage creates a new page following the rules in
// docs/technical-design.md "Template And Page Model":
//   - default title is "Untitled page" if missing
//   - templateId and pageData are mutually exclusive
//   - if pageData is provided, pageDataVersion is required
//   - if both omitted, an empty PageData skeleton is created
func (s *PageService) CreatePage(ctx context.Context, in CreatePageInput, actorID uuid.UUID) (*PageWithMeta, error) {
	if err := s.requireTeamRole(ctx, in.TeamID, actorID, true); err != nil {
		return nil, err
	}

	if in.TemplateID != nil && len(in.PageData) > 0 {
		return nil, ErrInvalidInput
	}

	title := DefaultPageTitle
	if in.Title != nil {
		if t := strings.TrimSpace(*in.Title); t != "" {
			title = t
		}
	}

	var pageData json.RawMessage
	var pageDataVersion int
	var templateID *uuid.UUID

	switch {
	case in.TemplateID != nil:
		tpl, err := s.templates.GetByID(ctx, s.pool, *in.TemplateID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return nil, ErrInvalidInput
			}
			return nil, fmt.Errorf("load template: %w", err)
		}
		if !tpl.IsActive {
			return nil, ErrInvalidInput
		}
		pageData = tpl.InitialPageData
		pageDataVersion = tpl.InitialPageDataVersion
		templateID = &tpl.ID
	case len(in.PageData) > 0:
		if in.PageDataVersion == nil || *in.PageDataVersion < 1 {
			return nil, ErrInvalidInput
		}
		if !isJSONObject(in.PageData) {
			return nil, ErrInvalidInput
		}
		pageData = in.PageData
		pageDataVersion = *in.PageDataVersion
	default:
		pageData = emptyPageDataSkeleton
		pageDataVersion = 1
	}

	folderIDs, err := s.validateFolderLinks(ctx, in.FolderIDs, in.TeamID)
	if err != nil {
		return nil, err
	}

	var page repository.Page
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		p, err := s.pages.CreatePage(ctx, tx, repository.CreatePageInput{
			TeamID: in.TeamID, TemplateID: templateID, Title: title,
			PageData: pageData, PageDataVersion: pageDataVersion, CreatedBy: actorID,
		})
		if err != nil {
			return err
		}
		for _, fid := range folderIDs {
			if err := s.pages.AddPageToFolder(ctx, tx, fid, p.ID, actorID); err != nil {
				return err
			}
		}
		page = p
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("create page: %w", err)
	}
	return s.hydrate(ctx, page)
}

// GetPage returns the page if the caller is a member of its team.
func (s *PageService) GetPage(ctx context.Context, pageID uuid.UUID, actorID uuid.UUID) (*PageWithMeta, error) {
	page, err := s.loadAndAuthz(ctx, pageID, actorID, false)
	if err != nil {
		return nil, err
	}
	return s.hydrate(ctx, page)
}

// ListPagesInput filters list queries.
type ListPagesInput struct {
	TeamID    *uuid.UUID
	FolderID  *uuid.UUID
	Published *bool
	Query     string
}

// ListPages returns the pages visible to the caller, applying optional
// filters. If TeamID is set, the caller must be a member of that team.
func (s *PageService) ListPages(ctx context.Context, in ListPagesInput, actorID uuid.UUID) ([]*PageWithMeta, error) {
	if in.TeamID != nil {
		if err := s.requireTeamRole(ctx, *in.TeamID, actorID, false); err != nil {
			return nil, err
		}
	}
	pages, err := s.pages.ListPages(ctx, s.pool, repository.ListPagesOptions{
		UserID: actorID, TeamID: in.TeamID, FolderID: in.FolderID,
		Published: in.Published, Query: in.Query,
	})
	if err != nil {
		return nil, fmt.Errorf("list pages: %w", err)
	}

	ids := make([]uuid.UUID, 0, len(pages))
	for _, p := range pages {
		ids = append(ids, p.ID)
	}
	folderMap, err := s.pages.FolderIDsByPage(ctx, s.pool, ids)
	if err != nil {
		return nil, err
	}
	users, err := s.collectUsers(ctx, pagesUserIDs(pages))
	if err != nil {
		return nil, err
	}

	out := make([]*PageWithMeta, 0, len(pages))
	for _, p := range pages {
		out = append(out, &PageWithMeta{
			Page:      p,
			FolderIDs: folderMap[p.ID],
			CreatedBy: users[p.CreatedBy],
			UpdatedBy: users[p.UpdatedBy],
		})
	}
	return out, nil
}

// UpdatePageInput holds the explicit-save patch payload.
type UpdatePageInput struct {
	Title           *string
	PageData        json.RawMessage
	PageDataVersion *int
}

// UpdatePage validates and applies an explicit-save PATCH. Must include at
// least title or the pair pageData+pageDataVersion. pageData updates also
// append a snapshot to page_versions.
func (s *PageService) UpdatePage(ctx context.Context, pageID uuid.UUID, in UpdatePageInput, actorID uuid.UUID) (*PageWithMeta, error) {
	page, err := s.loadAndAuthz(ctx, pageID, actorID, true)
	if err != nil {
		return nil, err
	}

	hasTitle := in.Title != nil
	hasData := len(in.PageData) > 0
	if !hasTitle && !hasData {
		return nil, ErrInvalidInput
	}

	var updateTitle *string
	if hasTitle {
		trimmed := strings.TrimSpace(*in.Title)
		if trimmed == "" {
			return nil, ErrInvalidInput
		}
		updateTitle = &trimmed
	}

	var newVersion *int
	if hasData {
		if in.PageDataVersion == nil {
			return nil, ErrInvalidInput
		}
		if !isJSONObject(in.PageData) {
			return nil, ErrInvalidInput
		}
		if *in.PageDataVersion < page.PageDataVersion {
			return nil, ErrPageDataVersionDowngrade
		}
		// Per docs/technical-design.md L140: once a page has an active
		// CRDT room or persisted CRDT state, direct PATCH pageData must
		// return 409. Title-only patches still pass through.
		// realtimeProbe() is never nil — the constructor seeds the
		// atomic with noRealtime{} and SetRealtimeProbe falls back to
		// the same on nil input.
		if s.realtimeProbe().IsRoomActive(pageID) {
			return nil, ErrPageHasCRDTState
		}
		if s.collaboration != nil {
			has, err := s.collaboration.HasAnyData(ctx, s.pool, pageID)
			if err != nil {
				return nil, fmt.Errorf("check collaboration data: %w", err)
			}
			if has {
				return nil, ErrPageHasCRDTState
			}
		}
		v := *in.PageDataVersion
		newVersion = &v
	}

	var updated repository.Page
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// When pageData is being written we will also append a row
		// to page_versions using MAX(version_number)+1. Two concurrent
		// PATCHes that both compute the same MAX would race the
		// (page_id, version_number) unique constraint and one would
		// surface as a 500. Take a row-level lock on the page first —
		// same pattern PublishPage uses — so callers serialise on the
		// version-number allocation. Title-only patches skip the lock
		// since UPDATE on the pages row already serialises itself.
		if hasData {
			if _, err := s.pages.LockPageByID(ctx, tx, pageID); err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					return ErrPageNotFound
				}
				return err
			}
		}
		p, err := s.pages.UpdatePage(ctx, tx, pageID, repository.UpdatePageInput{
			Title:           updateTitle,
			PageData:        in.PageData,
			PageDataVersion: newVersion,
			UpdatedBy:       actorID,
		})
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return ErrPageNotFound
			}
			return err
		}
		if hasData {
			if _, err := s.pageVersions.Snapshot(ctx, tx, repository.SnapshotInput{
				PageID: p.ID, PageData: p.PageData, PageDataVersion: p.PageDataVersion, CreatedBy: actorID,
			}); err != nil {
				return err
			}
		}
		updated = p
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.hydrate(ctx, updated)
}

// DeletePage soft-deletes the page. The caller must be editor or owner.
func (s *PageService) DeletePage(ctx context.Context, pageID, actorID uuid.UUID) error {
	if _, err := s.loadAndAuthz(ctx, pageID, actorID, true); err != nil {
		return err
	}
	if err := s.pages.SoftDeletePage(ctx, s.pool, pageID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrPageNotFound
		}
		return fmt.Errorf("delete page: %w", err)
	}
	return nil
}

// DuplicatePageInput optionally overrides the duplicate's title and folder
// membership. If empty, the duplicate keeps the source title with " (copy)"
// appended and does not inherit folder membership.
type DuplicatePageInput struct {
	Title     *string
	FolderIDs []uuid.UUID
}

// DuplicatePage creates a fresh page with the source's content. Publishing
// state is not copied — the duplicate is always unpublished. Per OpenAPI it
// returns the new Page.
func (s *PageService) DuplicatePage(ctx context.Context, pageID uuid.UUID, in DuplicatePageInput, actorID uuid.UUID) (*PageWithMeta, error) {
	src, err := s.loadAndAuthz(ctx, pageID, actorID, true)
	if err != nil {
		return nil, err
	}

	title := src.Title + " (copy)"
	if in.Title != nil {
		if t := strings.TrimSpace(*in.Title); t != "" {
			title = t
		}
	}

	folderIDs, err := s.validateFolderLinks(ctx, in.FolderIDs, src.TeamID)
	if err != nil {
		return nil, err
	}

	var dup repository.Page
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		p, err := s.pages.CreatePage(ctx, tx, repository.CreatePageInput{
			TeamID: src.TeamID, TemplateID: src.TemplateID, Title: title,
			PageData: src.PageData, PageDataVersion: src.PageDataVersion, CreatedBy: actorID,
		})
		if err != nil {
			return err
		}
		for _, fid := range folderIDs {
			if err := s.pages.AddPageToFolder(ctx, tx, fid, p.ID, actorID); err != nil {
				return err
			}
		}
		dup = p
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("duplicate page: %w", err)
	}
	return s.hydrate(ctx, dup)
}

// PublishPageInput holds the publish command. PageData is optional and is used
// by the realtime editor to atomically append the matching CRDT update and
// project the latest local snapshot before the publish version is recorded.
type PublishPageInput struct {
	Slug                *string
	PageData            json.RawMessage
	PreviewHTML         *string
	CollaborationUpdate []byte
}

// PublishPage marks the page published with the given slug (generated from
// the title if omitted). Snapshots to page_versions and records a publish
// event in page_publish_events. Returns 409-shaped ErrPublishSlugInUse when
// the slug is held by another active publication.
func (s *PageService) PublishPage(ctx context.Context, pageID uuid.UUID, in PublishPageInput, actorID uuid.UUID) (*PageWithMeta, error) {
	page, err := s.loadAndAuthz(ctx, pageID, actorID, true)
	if err != nil {
		return nil, err
	}
	hasProjection := len(in.PageData) > 0 || in.PreviewHTML != nil || len(in.CollaborationUpdate) > 0
	if hasProjection {
		if len(in.PageData) == 0 || len(in.CollaborationUpdate) == 0 {
			return nil, ErrInvalidInput
		}
		if !isJSONObject(in.PageData) {
			return nil, ErrInvalidInput
		}
		if s.collaboration == nil {
			return nil, fmt.Errorf("collaboration repository is required for publish snapshot projection")
		}
	}

	slug, err := s.resolvePublishSlug(page, in.Slug)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	slugPtr := slug

	var updated repository.Page
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Lock the page row so concurrent publishers serialise on
		// MAX(version_number)+1 in pageVersions.Snapshot below; without
		// this the unique (page_id, version_number) constraint races
		// and one caller surfaces as 500.
		locked, err := s.pages.LockPageByID(ctx, tx, page.ID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return ErrPageNotFound
			}
			return err
		}
		if hasProjection {
			if _, err := s.collaboration.AppendUpdate(ctx, tx, locked.ID, actorID, crdtProviderYJS, in.CollaborationUpdate); err != nil {
				return err
			}
			locked, err = s.pages.ProjectPageSnapshot(ctx, tx, locked.ID, actorID, in.PageData, in.PreviewHTML)
			if err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					return ErrPageNotFound
				}
				return err
			}
		}
		if _, err := s.pageVersions.Snapshot(ctx, tx, repository.SnapshotInput{
			PageID: locked.ID, PageData: locked.PageData, PageDataVersion: locked.PageDataVersion, CreatedBy: actorID,
		}); err != nil {
			return err
		}
		p, err := s.pages.SetPublication(ctx, tx, locked.ID, &slugPtr, &now, actorID)
		if err != nil {
			if errors.Is(err, repository.ErrUniqueViolation) {
				return ErrPublishSlugInUse
			}
			if errors.Is(err, repository.ErrNotFound) {
				return ErrPageNotFound
			}
			return err
		}
		if err := s.publishEvents.Record(ctx, tx, repository.PublishEventInput{
			PageID: p.ID, EventType: "publish", Slug: &slugPtr, CreatedBy: actorID,
		}); err != nil {
			return err
		}
		updated = p
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.hydrate(ctx, updated)
}

// UnpublishPage clears published_at while keeping published_slug as the
// preferred republish slug (per docs/technical-design.md L235).
func (s *PageService) UnpublishPage(ctx context.Context, pageID uuid.UUID, actorID uuid.UUID) (*PageWithMeta, error) {
	page, err := s.loadAndAuthz(ctx, pageID, actorID, true)
	if err != nil {
		return nil, err
	}
	if page.PublishedAt == nil {
		return s.hydrate(ctx, page) // already unpublished — idempotent
	}

	var updated repository.Page
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		p, err := s.pages.SetPublication(ctx, tx, page.ID, nil, nil, actorID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return ErrPageNotFound
			}
			return err
		}
		if err := s.publishEvents.Record(ctx, tx, repository.PublishEventInput{
			PageID: p.ID, EventType: "unpublish", Slug: page.PublishedSlug, CreatedBy: actorID,
		}); err != nil {
			return err
		}
		updated = p
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.hydrate(ctx, updated)
}

// AddPageToFolder validates that folder and page belong to the same active
// team, then inserts the link. Idempotent on re-add.
func (s *PageService) AddPageToFolder(ctx context.Context, pageID, folderID, actorID uuid.UUID) error {
	page, err := s.loadAndAuthz(ctx, pageID, actorID, true)
	if err != nil {
		return err
	}
	folder, err := s.folders.GetActiveFolderByID(ctx, s.pool, folderID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrFolderNotFound
		}
		return err
	}
	if folder.TeamID != page.TeamID {
		return ErrCrossTeamFolderLink
	}
	return s.pages.AddPageToFolder(ctx, s.pool, folderID, pageID, actorID)
}

// RemovePageFromFolder removes the link. Idempotent.
func (s *PageService) RemovePageFromFolder(ctx context.Context, pageID, folderID, actorID uuid.UUID) error {
	if _, err := s.loadAndAuthz(ctx, pageID, actorID, true); err != nil {
		return err
	}
	return s.pages.RemovePageFromFolder(ctx, s.pool, folderID, pageID)
}

// PublicPage is the read-only projection served by /v1/public/pages/{slug}.
type PublicPage struct {
	Slug            string
	Title           string
	PageData        json.RawMessage
	PageDataVersion int
	PreviewHTML     *string
}

// GetPublicPage returns the active published page or ErrPageNotFound.
func (s *PageService) GetPublicPage(ctx context.Context, slug string) (*PublicPage, error) {
	p, err := s.pages.GetPublicPageBySlug(ctx, s.pool, slug)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrPageNotFound
		}
		return nil, fmt.Errorf("get public page: %w", err)
	}
	slugVal := ""
	if p.PublishedSlug != nil {
		slugVal = *p.PublishedSlug
	}
	return &PublicPage{
		Slug: slugVal, Title: p.Title,
		PageData: p.PageData, PageDataVersion: p.PageDataVersion, PreviewHTML: p.PreviewHTML,
	}, nil
}

// PublishedURL returns the public URL for a slug, using the configured
// public app origin.
func (s *PageService) PublishedURL(slug string) string {
	return strings.TrimRight(s.cfg.HTTP.PublicOrigin, "/") + "/p/" + slug
}

// ----- helpers -----

// requireTeamRole returns ErrForbidden if the user is not a member or, when
// requireEdit is true, is a viewer.
func (s *PageService) requireTeamRole(ctx context.Context, teamID, userID uuid.UUID, requireEdit bool) error {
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

// loadAndAuthz fetches a page (excluding soft-deleted) and authorizes the
// caller against the page's team.
func (s *PageService) loadAndAuthz(ctx context.Context, pageID, actorID uuid.UUID, requireEdit bool) (repository.Page, error) {
	page, err := s.pages.GetPageByID(ctx, s.pool, pageID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return repository.Page{}, ErrPageNotFound
		}
		return repository.Page{}, err
	}
	if !pageActive(page) {
		return repository.Page{}, ErrPageNotFound
	}
	if err := s.requireTeamRole(ctx, page.TeamID, actorID, requireEdit); err != nil {
		return repository.Page{}, err
	}
	return page, nil
}

// validateFolderLinks resolves each folder id, ensures it belongs to the
// same team, and returns the validated set. Empty input returns nil.
func (s *PageService) validateFolderLinks(ctx context.Context, ids []uuid.UUID, teamID uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		f, err := s.folders.GetActiveFolderByID(ctx, s.pool, id)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return nil, ErrFolderNotFound
			}
			return nil, err
		}
		if f.TeamID != teamID {
			return nil, ErrCrossTeamFolderLink
		}
		out = append(out, id)
	}
	return out, nil
}

// collectUsers loads the users referenced by the given ids in ONE DB
// round-trip. Used to hydrate created_by / updated_by on PageSummary
// responses; the prior per-id GetUserByID loop was N+1 (one query per
// distinct author across a /v1/pages response). Missing ids are
// silently skipped so the caller can still render the page with an
// empty user shell when the author row has been deleted.
func (s *PageService) collectUsers(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]repository.User, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]repository.User{}, nil
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	unique := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	users, err := s.users.GetUsersByIDs(ctx, s.pool, unique)
	if err != nil {
		return nil, fmt.Errorf("load users: %w", err)
	}
	out := make(map[uuid.UUID]repository.User, len(users))
	for _, u := range users {
		out[u.ID] = u
	}
	return out, nil
}

func (s *PageService) hydrate(ctx context.Context, p repository.Page) (*PageWithMeta, error) {
	folderMap, err := s.pages.FolderIDsByPage(ctx, s.pool, []uuid.UUID{p.ID})
	if err != nil {
		return nil, err
	}
	users, err := s.collectUsers(ctx, []uuid.UUID{p.CreatedBy, p.UpdatedBy})
	if err != nil {
		return nil, err
	}
	return &PageWithMeta{
		Page:      p,
		FolderIDs: folderMap[p.ID],
		CreatedBy: users[p.CreatedBy],
		UpdatedBy: users[p.UpdatedBy],
	}, nil
}

var slugSafe = regexp.MustCompile(`[^a-z0-9]+`)

// resolvePublishSlug picks the slug to publish under. Order of preference:
// (1) explicit client-provided slug, (2) the page's prior published_slug
// (preferred republish slug), (3) derived from title. Validation: 1–100
// chars, [a-z0-9-]+.
func (s *PageService) resolvePublishSlug(p repository.Page, requested *string) (string, error) {
	var candidate string
	switch {
	case requested != nil && strings.TrimSpace(*requested) != "":
		candidate = strings.TrimSpace(*requested)
	case p.PublishedSlug != nil && *p.PublishedSlug != "":
		candidate = *p.PublishedSlug
	default:
		candidate = slugify(p.Title)
	}
	if candidate == "" {
		// Title was empty/non-ASCII — fall back to short id slug.
		candidate = "page-" + p.ID.String()[:8]
	}
	if len(candidate) > 100 || !validSlug(candidate) {
		return "", ErrInvalidInput
	}
	return candidate, nil
}

func slugify(in string) string {
	lowered := strings.ToLower(in)
	replaced := slugSafe.ReplaceAllString(lowered, "-")
	return strings.Trim(replaced, "-")
}

func validSlug(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-':
		default:
			return false
		}
	}
	return true
}

// pageActive reports whether the page is not soft-deleted. GetPageByID
// returns deleted rows too, so service-layer callers must filter explicitly.
func pageActive(p repository.Page) bool {
	return p.DeletedAt == nil
}

func pagesUserIDs(pages []repository.Page) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(pages)*2)
	for _, p := range pages {
		out = append(out, p.CreatedBy, p.UpdatedBy)
	}
	return out
}

func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed)
}
