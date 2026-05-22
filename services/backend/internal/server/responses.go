package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/vietanhrs/flodraw/services/backend/internal/httputil"
	"github.com/vietanhrs/flodraw/services/backend/internal/repository"
	"github.com/vietanhrs/flodraw/services/backend/internal/service"
)

const errCodeNotFound = "not_found"

// errorBody is the OpenAPI Error schema.
type errorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// writeJSON is a thin package-local alias for httputil.WriteJSON so the
// many existing handler call sites stay compact (writeJSON(...) vs
// httputil.WriteJSON(...)). All package-local writers route through
// here so there's exactly one place that touches Content-Type +
// json.Encoder.
func writeJSON(w http.ResponseWriter, status int, body any) {
	httputil.WriteJSON(w, status, body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Code: code, Message: message})
}

// serviceErrorMapping is one row in the service-error registry —
// (sentinel, HTTP status, stable error code, human message). One row
// per sentinel; the writeServiceError loop picks the first match via
// errors.Is so wrapped errors still match their root cause.
type serviceErrorMapping struct {
	err     error
	status  int
	code    string
	message string
}

// serviceErrorMappings replaces the previous ~30-case switch with a
// declarative table. New service errors land here as a single new
// entry instead of another `case` arm, and the mapping for each
// sentinel sits on a single readable line. Order matters: the loop
// uses errors.Is, so a more-specific sentinel must precede any
// sentinel it wraps. None of the current entries wrap each other, but
// keeping the table append-only avoids future surprises.
var serviceErrorMappings = []serviceErrorMapping{
	{service.ErrInvalidInput, http.StatusBadRequest, "invalid_input", "request payload failed validation"},
	{service.ErrInvalidCredentials, http.StatusUnauthorized, "invalid_credentials", "email or password is incorrect"},
	{service.ErrEmailInUse, http.StatusConflict, "email_in_use", "an account with this email already exists"},
	{service.ErrSessionNotFound, http.StatusUnauthorized, "unauthorized", "session expired or missing"},
	{service.ErrOAuthNotConfigured, http.StatusServiceUnavailable, "oauth_not_configured", "Google sign-in is not configured"},
	{service.ErrInvalidOAuthState, http.StatusBadRequest, "oauth_state_invalid", "OAuth state is invalid or expired"},
	{service.ErrGoogleEmailNotVerified, http.StatusForbidden, "email_not_verified", "Google account email must be verified"},
	{service.ErrVerificationTokenInvalid, http.StatusGone, "verification_token_invalid", "verification token is invalid"},
	{service.ErrVerificationTokenExpired, http.StatusGone, "verification_token_expired", "verification token has expired"},
	{service.ErrVerificationTokenConsumed, http.StatusGone, "verification_token_consumed", "verification token already used"},
	{service.ErrCategoryNotFound, http.StatusNotFound, errCodeNotFound, "category not found"},
	{service.ErrCategorySlugInUse, http.StatusConflict, "slug_in_use", "category slug already in use"},
	{service.ErrTemplateNotFound, http.StatusNotFound, errCodeNotFound, "template not found"},
	{service.ErrTemplateSlugInUse, http.StatusConflict, "slug_in_use", "template slug already in use"},
	{service.ErrForbidden, http.StatusForbidden, "forbidden", "you do not have permission for this resource"},
	{service.ErrPageNotFound, http.StatusNotFound, errCodeNotFound, "page not found"},
	{service.ErrFolderNotFound, http.StatusNotFound, errCodeNotFound, "folder not found"},
	{service.ErrPageDataVersionDowngrade, http.StatusBadRequest, "page_data_version_downgrade", "pageDataVersion must be >= current version"},
	{service.ErrPublishSlugInUse, http.StatusConflict, "slug_in_use", "publish slug is held by another active page"},
	{service.ErrPageHasCRDTState, http.StatusConflict, "page_has_crdt_state", "page is in realtime collaboration; write through the collaboration websocket"},
	{service.ErrCrossTeamFolderLink, http.StatusBadRequest, "invalid_input", "folder and page must belong to the same team"},
	{service.ErrTeamNotFound, http.StatusNotFound, errCodeNotFound, "team not found"},
	{service.ErrInviteNotFound, http.StatusNotFound, errCodeNotFound, "invite not found"},
	{service.ErrInviteTokenExpired, http.StatusGone, "invite_token_expired", "invite token has expired"},
	{service.ErrInviteNotPending, http.StatusConflict, "invite_not_pending", "invite is not pending"},
	{service.ErrInviteEmailMismatch, http.StatusBadRequest, "invite_email_mismatch", "invite email does not match account email"},
	{service.ErrEmailNotVerified, http.StatusForbidden, "email_not_verified", "email must be verified for this action"},
	{service.ErrCannotModifyOwner, http.StatusBadRequest, "invalid_input", "cannot modify the team owner via this endpoint"},
}

// writeServiceError maps a service-layer error to the canonical HTTP
// response via the serviceErrorMappings table. Unknown errors are
// logged at error level — using the request-scoped logger from ctx,
// so request_id / trace_id / user_id are attached — and returned as
// internal_error so callers never see DB internals.
func writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	for _, m := range serviceErrorMappings {
		if errors.Is(err, m.err) {
			writeError(w, m.status, m.code, m.message)
			return
		}
	}
	// slog.Default's handler is the ContextHandler installed in
	// NewLogger, so request_id / trace_id / user_id attached to ctx
	// flow into this log line automatically.
	slog.Default().ErrorContext(r.Context(), "unhandled service error", slog.Any("error", err))
	writeError(w, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
}

// ----- OpenAPI response bodies -----

type userBody struct {
	ID              uuid.UUID  `json:"id"`
	Email           string     `json:"email"`
	DisplayName     string     `json:"displayName"`
	AvatarURL       *string    `json:"avatarUrl"`
	IsEmailVerified bool       `json:"isEmailVerified"`
	EmailVerifiedAt *time.Time `json:"emailVerifiedAt"`
}

type teamBody struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	OwnerUserID      uuid.UUID `json:"ownerUserId"`
	OwnerDisplayName string    `json:"ownerDisplayName,omitempty"`
	Role             string    `json:"role"`
}

type authResponse struct {
	User  userBody   `json:"user"`
	Teams []teamBody `json:"teams"`
}

type meResponse struct {
	authResponse
	IsAdmin bool `json:"isAdmin"`
}

type csrfResponse struct {
	Token string `json:"token"`
}

func toUserBody(u repository.User) userBody {
	return userBody{
		ID:              u.ID,
		Email:           u.Email,
		DisplayName:     u.DisplayName,
		AvatarURL:       u.AvatarURL,
		IsEmailVerified: u.EmailVerifiedAt != nil,
		EmailVerifiedAt: u.EmailVerifiedAt,
	}
}

func toTeamBodies(teams []repository.UserTeam) []teamBody {
	out := make([]teamBody, 0, len(teams))
	for _, t := range teams {
		out = append(out, teamBody{
			ID: t.ID, Name: t.Name, OwnerUserID: t.OwnerUserID,
			OwnerDisplayName: t.OwnerDisplayName, Role: t.Role,
		})
	}
	return out
}

// ----- Category / Template response bodies (OpenAPI) -----

type categoryBody struct {
	ID        uuid.UUID `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	SortOrder int       `json:"sortOrder"`
	IsActive  bool      `json:"isActive"`
}

func toCategoryBody(c repository.Category) categoryBody {
	return categoryBody{
		ID:        c.ID,
		Slug:      c.Slug,
		Name:      c.Name,
		SortOrder: c.SortOrder,
		IsActive:  c.IsActive,
	}
}

func toCategoryBodies(cs []repository.Category) []categoryBody {
	out := make([]categoryBody, 0, len(cs))
	for _, c := range cs {
		out = append(out, toCategoryBody(c))
	}
	return out
}

type templateSummaryBody struct {
	ID          uuid.UUID `json:"id"`
	CategoryID  uuid.UUID `json:"categoryId"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	PreviewHTML *string   `json:"previewHtml"`
	SortOrder   int       `json:"sortOrder"`
}

type templateBody struct {
	templateSummaryBody
	InitialPageData        json.RawMessage `json:"initialPageData"`
	InitialPageDataVersion int             `json:"initialPageDataVersion"`
	IsActive               bool            `json:"isActive"`
}

func toTemplateSummaryBody(t repository.Template) templateSummaryBody {
	return templateSummaryBody{
		ID:          t.ID,
		CategoryID:  t.CategoryID,
		Slug:        t.Slug,
		Name:        t.Name,
		Description: t.Description,
		PreviewHTML: t.PreviewHTML,
		SortOrder:   t.SortOrder,
	}
}

func toTemplateSummaryBodies(ts []repository.Template) []templateSummaryBody {
	out := make([]templateSummaryBody, 0, len(ts))
	for _, t := range ts {
		out = append(out, toTemplateSummaryBody(t))
	}
	return out
}

func toTemplateBody(t repository.Template) templateBody {
	return templateBody{
		templateSummaryBody:    toTemplateSummaryBody(t),
		InitialPageData:        t.InitialPageData,
		InitialPageDataVersion: t.InitialPageDataVersion,
		IsActive:               t.IsActive,
	}
}

func toTemplateBodies(ts []repository.Template) []templateBody {
	out := make([]templateBody, 0, len(ts))
	for _, t := range ts {
		out = append(out, toTemplateBody(t))
	}
	return out
}

// ----- Page / Folder / Public response bodies (OpenAPI) -----

type pageSummaryBody struct {
	ID            uuid.UUID   `json:"id"`
	TeamID        uuid.UUID   `json:"teamId"`
	FolderIDs     []uuid.UUID `json:"folderIds,omitempty"`
	Title         string      `json:"title"`
	PublishedSlug *string     `json:"publishedSlug"`
	PublishedURL  *string     `json:"publishedUrl"`
	PreviewHTML   *string     `json:"previewHtml"`
	UpdatedAt     time.Time   `json:"updatedAt"`
	UpdatedBy     userBody    `json:"updatedBy"`
}

type pageBody struct {
	pageSummaryBody
	PageData        json.RawMessage `json:"pageData"`
	PageDataVersion int             `json:"pageDataVersion"`
	CreatedAt       time.Time       `json:"createdAt"`
	CreatedBy       userBody        `json:"createdBy"`
}

// toPageSummary projects a hydrated page into the wire summary shape. The
// publishedUrl helper composes <publicOrigin>/p/<slug>.
func toPageSummary(m *service.PageWithMeta, publishedURL func(string) string) pageSummaryBody {
	var url *string
	if m.Page.PublishedSlug != nil && m.Page.PublishedAt != nil {
		u := publishedURL(*m.Page.PublishedSlug)
		url = &u
	}
	folders := m.FolderIDs
	if folders == nil {
		folders = []uuid.UUID{}
	}
	return pageSummaryBody{
		ID:            m.Page.ID,
		TeamID:        m.Page.TeamID,
		FolderIDs:     folders,
		Title:         m.Page.Title,
		PublishedSlug: m.Page.PublishedSlug,
		PublishedURL:  url,
		PreviewHTML:   m.Page.PreviewHTML,
		UpdatedAt:     m.Page.UpdatedAt,
		UpdatedBy:     toUserBody(m.UpdatedBy),
	}
}

func toPageSummaries(ms []*service.PageWithMeta, publishedURL func(string) string) []pageSummaryBody {
	out := make([]pageSummaryBody, 0, len(ms))
	for _, m := range ms {
		out = append(out, toPageSummary(m, publishedURL))
	}
	return out
}

func toPage(m *service.PageWithMeta, publishedURL func(string) string) pageBody {
	return pageBody{
		pageSummaryBody: toPageSummary(m, publishedURL),
		PageData:        m.Page.PageData,
		PageDataVersion: m.Page.PageDataVersion,
		CreatedAt:       m.Page.CreatedAt,
		CreatedBy:       toUserBody(m.CreatedBy),
	}
}

type folderBody struct {
	ID        uuid.UUID `json:"id"`
	TeamID    uuid.UUID `json:"teamId"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type folderDetailBody struct {
	folderBody
	Pages []pageSummaryBody `json:"pages"`
}

func toFolder(f repository.Folder) folderBody {
	return folderBody{ID: f.ID, TeamID: f.TeamID, Name: f.Name, CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt}
}

func toFolders(fs []repository.Folder) []folderBody {
	out := make([]folderBody, 0, len(fs))
	for _, f := range fs {
		out = append(out, toFolder(f))
	}
	return out
}

type publicPageBody struct {
	Slug            string          `json:"slug"`
	Title           string          `json:"title"`
	PageData        json.RawMessage `json:"pageData"`
	PageDataVersion int             `json:"pageDataVersion"`
	PreviewHTML     *string         `json:"previewHtml"`
}
