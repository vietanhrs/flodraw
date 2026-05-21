# Technical Design - flodraw

## Objectives

Build `flodraw` as a private GitHub monorepo for a backend-enabled page builder platform based on the current `flodesk-draw` application.

The first version of this repository contains documentation and placeholders only. The user web app should not be migrated into the monorepo until the backend contracts and migration plan are clear.

## Product Requirements

User web app:

- Support login/signup with Google account and email/password.
- Fetch template categories and templates from the backend instead of static client files.
- Show pages created by the user, including title, preview, last updated time, and updater.
- Create a new page, edit page metadata, delete page, duplicate page, and add or move a page into folders.
- Show folders created by the user, including folder preview and contained pages.
- Rename and delete folders.
- Add pages to multiple folders or remove pages from a folder. Moving a page means removing it from folder A and adding it to folder B.
- Manage team collaborators: invite/add members and remove members.
- Support separate team roles:
  - owner/editor can edit pages in the team.
  - viewer can open and preview pages but cannot edit.
- Support realtime multi-user editing on a page, including remote changes and active editor presence similar to Google Docs.
- Support public share/publish URLs using the public app hostname.

Admin web app:

- Only configured admin accounts can access it.
- View, add, edit, and remove categories.
- View, add, edit, and remove templates.
- Template data includes name, category, initial page data, and iframe/preview data.

Backend:

- Implemented in Go.
- Use a conventional Go service layout with config, health/version endpoints, logging, tracing, REST routes, and WebSocket support.

## Current flodesk-draw Background

`flodesk-draw` is currently a fully client-side React application.

Observed implementation shape:

- Tech stack: React 19, TypeScript, Vite, React Router, Grain, Bun, Vitest, Playwright.
- Routes:
  - `/` redirects to `/templates`.
  - `/templates` lists built-in templates.
  - `/templates/:templateId` opens a selected template in the editor.
  - `/editor` opens a blank page or a locally loaded `.flodesk` file.
- Static catalog:
  - `src/data/categories.ts` defines category IDs and labels.
  - `src/data/templates.ts` defines template metadata and preview HTML.
- Editor data model:
  - `PageData` has title, page background/padding, and rows.
  - `PageRow` has layout/background/padding/margin/columns.
  - Elements are typed blocks: heading, paragraph, quote, image, video, button, divider, spacer, social.
- Editor state:
  - React context + reducer hold page state, selection, viewport, undo/redo history, and element menu state.
  - Changes are local only.
- Persistence/export:
  - Page drafts can be saved/opened as local `.flodesk` JSON files.
  - Static HTML export is generated entirely in browser.

The important migration point is that the existing `PageData` schema is already useful as the persisted page snapshot format. The backend should store it as versioned JSON, while realtime collaboration adds a separate operation/update stream.

## Proposed Monorepo Structure

```
flodraw/
  apps/
    web/                 # migrated user app
    admin/               # admin app with same frontend stack
  services/
    backend/             # Go backend service
  docs/
    technical-design.md
    database-schema.md
    api/openapi.yaml
```

Future frontend package sharing can be added after migration:

- `packages/ui` for shared app shell/components if Grain wrappers grow.
- `packages/contracts` for generated TypeScript API clients and shared schemas.
- `packages/editor-core` only if editor state/export logic needs to be shared across web/admin/preview tooling.

## Architecture Proposal

Use one Go backend service for the first backend-enabled version:

- REST API for auth, templates, categories, pages, folders, teams, and admin CRUD.
- WebSocket endpoint for realtime collaboration sessions.
- PostgreSQL for relational data, JSON page snapshots, and collaboration update persistence.
- Object storage can be added later for template preview images, uploaded media, and exported artifacts. Initial design can keep image/video URLs external, matching the current app.

High-level flow:

1. User signs in with Google OAuth or email/password.
2. Web app loads categories/templates through REST.
3. User creates a page from a template or blank page.
4. Backend stores page metadata and initial `PageData` snapshot.
5. Opening a page loads metadata, latest snapshot, and collaboration state.
6. Web app connects to `/v1/pages/{pageId}/collaboration` WebSocket.
7. Local edits produce collaboration updates and local UI changes.
8. Backend broadcasts updates to active collaborators and persists updates/snapshots.
9. Presence events update the header list of active editors.

## Realtime Collaboration Design

Recommendation: use a CRDT-based document model, preferably Yjs on the web client, with the Go backend acting as an authenticated relay and persistence service.

Rationale:

- Realtime multi-user editing is explicitly important and advanced.
- CRDT avoids central operation ordering complexity and handles offline/reconnect better than a hand-rolled last-write-wins model.
- The existing editor state can migrate incrementally: start by mapping backend `PageData` to a CRDT document, then keep reducer actions as local adapters over CRDT updates.

Backend responsibilities:

- Authenticate the WebSocket connection.
- Authorize that the user can edit the page through team role permissions.
- Track active presence per page.
- Broadcast document updates to connected clients in the same page room.
- Persist binary CRDT updates and periodic compacted snapshots.
- Expose the latest persisted page snapshot through REST for page list and initial load.

Client responsibilities:

- Convert existing editor actions into CRDT transactions.
- Apply remote CRDT updates to the editor state.
- Render presence from WebSocket awareness messages.
- Keep undo/redo scoped carefully. Local undo should not erase remote edits.

Fallback for the first MVP:

- Implement REST CRUD for pages/folders/templates first.
- Keep editor changes saved through explicit save/update snapshot.
- Add CRDT WebSocket collaboration as the next milestone before calling the product collaborative.
- `PATCH /v1/pages/{pageId}` with `pageData` is the explicit-save path before realtime collaboration ships. Once a page has an active CRDT room or persisted CRDT state, direct `PATCH pageData` must return `409 Conflict`; writes must enter through CRDT updates so the REST snapshot cannot race and be overwritten by the compactor.

WebSocket auth and protocol:

- Collaboration WebSocket uses the same opaque server session as REST. If the API host differs from the app host, the session cookie must be issued with `SameSite=None; Secure`, WebSocket upgrade requests must allow credentials from the app origin, and the backend must still authorize the page after upgrade.
- Minimum client-to-server messages: `join` with page/client metadata, `awareness` for cursor/selection/user color, `doc-update` carrying the binary CRDT update plus the current PageData projection when the client can provide it, and `leave`.
- Minimum server-to-client messages: `joined`, `presence-list`, `awareness`, `doc-update`, `doc-ack`, `error`, and `kicked`.
- Rate limits are required for login/signup attempts, invite and verification token endpoints, REST mutation bursts, WebSocket connection count per user/page, and WebSocket message throughput. Invite and verification tokens must be high entropy (at least 128 bits) and accept/decline/confirm endpoints should rate-limit per IP and per token prefix to reduce enumeration risk. Exact thresholds are implementation configuration, not part of this first contract.

Snapshot lifecycle:

- Realtime updates are appended to `page_collaboration_updates`.
- The state row is created on first compaction and updated thereafter; `state_version` defaults to 0 so the first compaction picks up all updates.
- A background compactor or the active room owner process applies updates where `page_collaboration_updates.id > page_collaboration_states.state_version`, writes a compacted CRDT state to `page_collaboration_states`, and stores the max applied update id as the new `state_version`. In the same transaction it projects the CRDT document back to canonical `PageData`, regenerates or clears `pages.preview_html`, updates `pages.page_data`, sets `pages.updated_by` to the latest `page_collaboration_updates.user_id` in the compacted batch, and sets `pages.updated_at = GREATEST(pages.updated_at, latest_update.created_at)`. This keeps page list ordering and “updated by whom” aligned with realtime edits without allowing timestamps to move backward.
- REST reads, page lists, and already-published public pages use `pages.page_data`/`pages.preview_html`, so this projection step prevents REST, public rendering, and WebSocket state from drifting indefinitely.

## Auth And Authorization

Authentication methods:

- Google OAuth login/signup.
- Email/password signup and login.
- Google OAuth signups set `email_verified_at` immediately because Google has already verified the account email upstream; the separate email-verification flow applies to email/password accounts.
- Session cookies are opaque server session IDs backed by the `sessions` table. Use HTTP-only and Secure cookies; use SameSite=Lax only when app/API are same-site, otherwise SameSite=None with CORS credentials.
- Sessions are fixed-duration for MVP. Login/OAuth creates a fresh session; logout revokes it. Sliding extension and refresh-token rotation are deferred until the security model needs long-lived sessions.
- Cookie-auth mutating endpoints must include `X-CSRF-Token` from `GET /v1/auth/csrf`.
- Email verification uses persisted `email_verification_tokens` rows with hashed tokens, expiry, consumed timestamp, and optional pending invite token hash. The row stores the email being verified so future email-change flows can verify a new address before it replaces `users.email`.

Authorization model:

- Every user belongs to at least one team and may belong to many teams.
- Each user can own/manage at most one team.
- Signup creates a personal owner team by default. A user may later join other teams as editor/viewer, but cannot create or own a second team.
- Pages and folders are owned by a team.
- Team members with owner/editor roles can edit pages.
- Team members with viewer role can read/preview pages but cannot edit or collaborate.
- Team management actions are owner-only for MVP: inviting members, listing/cancelling/resending invites, changing member roles, and removing members. Editors can edit pages but cannot manage collaborators.
- If owner transfer is added later, it must update `teams.owner_user_id` and the matching `team_members` owner row in the same transaction.
- Email/password accounts must verify email before they can invite collaborators or accept team invites.
- Invites can target emails without existing users. Signup may include an optional invite token claim, or the signed-in user may later call `POST /v1/invites/accept` with the token in the body. Email/password signup stores the claim hash on the email-verification token row and auto-attempts invite acceptance after verification succeeds; Google OAuth carries the optional invite token through an opaque server-side OAuth state reference and can accept immediately because email verification is immediate. If OAuth invite acceptance fails, callback redirects to the public app origin's signup/login route with `?error=invite_token_expired`, `?error=invite_not_pending`, or `?error=invite_email_mismatch` and does not create the user. If the invite token is expired, not pending, or its email does not match the signup email, email/password signup returns `400 invite_token_expired`, `400 invite_not_pending`, or `400 invite_email_mismatch` and does not create the user. The request body token authorizes invite lookup; the server accepts the invite only when the authenticated user's verified email matches the invite email. Email storage and matching are case-insensitive.
- Admin app access is controlled by an explicit `admins` table or config-backed bootstrap list.
- The first admin can be bootstrapped from config, which is why `admins.created_by` is nullable. Later admins are granted by existing admins.
- Admin endpoints share the same session cookie as the user app; authorization is server-side through the `admins` table.
- Admin capability is separate from team membership and does not create a team-level role.

- Invited users cannot access team pages before accepting the invite; invite acceptance creates the team membership. Declining an invite does not require a session because the request body token authorizes that action.
- Invite create and resend both operate on the existing pending invite row for the same team/email, including expired pending rows. Resend refreshes `last_sent_at` and extends `expires_at = now() + invite_ttl`; terminal invites require creating a new row.
- If email verification succeeds but the stored pending invite claim can no longer be accepted, verification still succeeds and the claim is discarded; the client should refresh `GET /v1/me` and show that no new team was joined.

## Template And Page Model

Templates:

- Admin-managed records.
- Belong to a category.
- Store initial `PageData` JSON.
- Store `initial_page_data_version` so template data can be validated and migrated with the same version-gated rules as pages.
- Store preview HTML generated from initial page data. Admin iframe preview should use this stored HTML.
- Template preview HTML must be sanitized when written and rendered inside sandboxed iframes in both user and admin apps.
- Can be activated/deactivated without hard delete.

Pages:

- Created blank or from a template.
- If create request omits `title`, the backend uses the MVP literal `Untitled page`. Future localized clients can send their own default title or move to a nullable title plus frontend i18n fallback. `templateId` and `pageData` are mutually exclusive. If neither is provided, the backend creates a default empty `PageData` skeleton so clients can start a blank page without constructing editor JSON: `{ "backgroundColor": "#ffffff", "paddingX": 0, "paddingY": 0, "rows": [] }`.
- Pages created from a template inherit `page_data_version` from the template's `initial_page_data_version`; blank pages start at version 1. When clients provide `pageData` on create or explicit save, they must also provide `pageDataVersion`.
- `pageDataVersion` on update must be greater than or equal to the current page version; downgrades return `400 page_data_version_downgrade`.
- PATCH page must include at least `title` or the pair `pageData` plus `pageDataVersion`; empty PATCH bodies are invalid.
- Store metadata separately from page content.
- `pages.title` is the source of truth for the title used in lists, editors, and public rendering. `PageData` should not contain a separate title field in the backend contract; if a legacy `.flodesk` file includes one, import should copy it into `pages.title`.
- Store latest content snapshot as versioned JSON plus `page_data_version`.
- `PageData` validation is gated by `page_data_version`; the API schema stays permissive until editor element schemas are generated from code.
- `pages.preview_html` is generated from `pages.page_data` and is a cache/render artifact, not a user-edited field.
- The existing client editor still has a legacy title field inside its local page data type. The web-app adapter/migration must map legacy editor `PageData.title` to backend `pages.title` on load/save/import so title state is not duplicated or dropped.
- Track creator/updater timestamps and user IDs.
- Page creation sets updater to creator so page lists can always render “updated by whom.”
- Can belong to zero, one, or many folders.
- Can be published to a public URL on the public app hostname.
- Pages do not move between teams. `pages.team_id` is immutable after creation.

Folders:

- Team-scoped containers.
- Contain pages for organization only; permissions remain team/page based.
- Folder membership is many-to-many through a join table.

Publishing:

- Publishing is explicit per page.
- A published page gets a stable public slug and renders at the public app route `/p/{slug}`.
- The public app route `/p/{slug}` calls the backend data endpoint `/v1/public/pages/{slug}` and renders stored `previewHtml`, or hydrates `PageData` when an interactive renderer is needed.
- Public page payloads include `pageDataVersion` so hydrated renderers can choose the right migration/validation path.
- Public read does not require authentication.
- Published pages serve the latest compacted snapshot automatically; users do not need a separate republish action after every edit.
- Editing remains authenticated and permission checked.
- Unpublishing clears `pages.published_at`, disables public access, and keeps page content intact. It keeps `pages.published_slug` as the preferred republish slug, but it is not reserved while unpublished; another page may claim that slug, and the original page must choose a new slug or receive `409 Conflict` on republish. Publish/unpublish history lives in `page_publish_events`.

## Backend Service Shape

Suggested Go service layout:

- `cmd/main.go` initializes config, logger, tracer, and server.
- `config` owns environment parsing.
- `serve` owns HTTP server, recovery, health, and version routes.
- `server` owns REST route registration and WebSocket upgrade.
- `internal/service` owns business use cases.
- `internal/repository` should be added for PostgreSQL access.
- `internal/auth` should be added for OAuth, password hashing, sessions, and middleware.
- `internal/realtime` should be added for collaboration rooms and presence.

Recommended libraries can be chosen during implementation, but keep the public contract stable through OpenAPI and a small WebSocket protocol document.

## Non-Goals For The First Documentation Phase

- Migrating `flodesk-draw` source into `apps/web`.
- Implementing backend code.
- Adding media upload/asset management.
- Billing or subscription.
- Fine-grained page-level ACLs beyond team role and public publish status.
- Self-service leave-team flow. MVP supports owner/member management through team member removal only.
- Self-service owner transfer. The schema supports a transactional transfer for a later admin/internal operation, but there is no MVP API endpoint for users to transfer ownership.
- Changing an account email. The verification token schema is ready for a future email-change flow, but MVP only verifies the signup email.

## Action Plan

1. Initialize private GitHub repo and monorepo placeholders.
2. Write HLD, database schema, and OpenAPI draft.
3. Confirm Implementation Defaults with product/engineering.
4. Scaffold Go backend using the documented service layout.
5. Create database migrations.
6. Implement auth/session foundations.
7. Implement category/template read APIs and admin CRUD.
8. Migrate user app template/category loading to backend.
9. Implement pages/folders/team APIs.
10. Migrate user app page list and page persistence.
11. Implement realtime collaboration WebSocket and client integration.
12. Add tests: backend service tests, generated API client tests, frontend integration tests, and Playwright collaborative smoke tests.

## Implementation Defaults

- Database: PostgreSQL.
- Public URL shape: `/p/{slug}` on the public app hostname.
- Session model: opaque server session cookie backed by the `sessions` table.
- Google OAuth: implemented by the Go backend using provider configuration.
- Team list: `GET /v1/me` is the team listing endpoint for MVP and includes the current user's role per team; clients should refresh it after team membership changes.
