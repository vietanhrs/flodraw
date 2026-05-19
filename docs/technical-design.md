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
- Add pages to multiple folders, move pages between folder sets, or remove pages from a folder.
- Manage team collaborators: invite/add members and remove members.
- Support separate team roles:
  - owner/admin/editor can edit pages in the team.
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
- The existing editor state can migrate incrementally: start by mapping `PageData` to a CRDT document, then keep reducer actions as local adapters over CRDT updates.

Backend responsibilities:

- Authenticate the WebSocket connection.
- Authorize that the user can edit the page through owner/team/collaborator permissions.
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

## Auth And Authorization

Authentication methods:

- Google OAuth login/signup.
- Email/password signup and login.
- Session can be cookie-based for browser apps. Use HTTP-only, Secure, SameSite=Lax cookies.

Authorization model:

- Every user belongs to at least one team and may belong to many teams.
- Each user can own/manage at most one team.
- Pages and folders are owned by a team.
- Team members with owner/admin/editor roles can edit pages.
- Team members with viewer role can read/preview pages but cannot edit or collaborate.
- Admin app access is controlled by an explicit `admins` table or config-backed bootstrap list.
- Admin capability is separate from team membership.

Open decision: whether invited users can access pages before accepting the invite. Recommended default: no, invite acceptance creates team membership.

## Template And Page Model

Templates:

- Admin-managed records.
- Belong to a category.
- Store initial `PageData` JSON.
- Store preview HTML generated from initial page data. Admin iframe preview should use this stored HTML.
- Can be activated/deactivated without hard delete.

Pages:

- Created blank or from a template.
- Store metadata separately from page content.
- Store latest content snapshot as versioned JSON.
- Track creator/updater timestamps and user IDs.
- Can belong to zero, one, or many folders.
- Can be published to a public URL on the public app hostname.

Folders:

- Team-scoped containers.
- Contain pages for organization only; permissions remain team/page based.
- Folder membership is many-to-many through a join table.

Publishing:

- Publishing is explicit per page.
- A published page gets a stable public slug.
- Public read should render the stored page data/preview output without requiring authentication.
- Editing remains authenticated and permission checked.
- Unpublishing disables public access without deleting page content.

## Backend Service Shape

The Go service should follow the referenced BFF scaffold style:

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

## Action Plan

1. Initialize private GitHub repo and monorepo placeholders.
2. Write HLD, database schema, and OpenAPI draft.
3. Review open questions with product/engineering.
4. Scaffold Go backend from the BFF reference style.
5. Create database migrations.
6. Implement auth/session foundations.
7. Implement category/template read APIs and admin CRUD.
8. Migrate user app template/category loading to backend.
9. Implement pages/folders/team APIs.
10. Migrate user app page list and page persistence.
11. Implement realtime collaboration WebSocket and client integration.
12. Add tests: backend service tests, generated API client tests, frontend integration tests, and Playwright collaborative smoke tests.

## Open Questions

- Should teams be created automatically at signup, or only when a user explicitly creates their owner team?
- What public URL shape should be used: `/{slug}`, `/p/{slug}`, or a custom page path?
- Should published pages render from latest saved snapshot only, or can realtime collaborative edits auto-publish?
- Should email/password accounts require email verification before team collaboration is allowed?
- Which database is preferred for production deployment? This design assumes PostgreSQL.
- Which auth provider should own Google OAuth client configuration, or should the Go service implement OAuth directly?
