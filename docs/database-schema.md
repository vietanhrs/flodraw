# Database Schema

Assumption: PostgreSQL.

The schema separates metadata from page content. Page content uses the existing `PageData` shape from `flodesk-draw` as versioned JSON. Realtime collaboration stores compacted document state plus append-only updates.

## Extensions

```sql
CREATE EXTENSION IF NOT EXISTS pgcrypto;
```

## Core Tables

```sql
CREATE TABLE users (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  email TEXT NOT NULL UNIQUE,
  display_name TEXT NOT NULL,
  avatar_url TEXT,
  password_hash TEXT,
  email_verified_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE user_identities (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider TEXT NOT NULL,
  provider_subject TEXT NOT NULL,
  email TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (provider, provider_subject)
);

CREATE TABLE sessions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash TEXT NOT NULL UNIQUE,
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  revoked_at TIMESTAMPTZ
);

CREATE TABLE admins (
  user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  created_by UUID REFERENCES users(id)
);
```

## Team Tables

```sql
CREATE TABLE teams (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name TEXT NOT NULL,
  created_by UUID NOT NULL REFERENCES users(id),
  owner_user_id UUID NOT NULL REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (owner_user_id)
);

CREATE TABLE team_members (
  team_id UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role TEXT NOT NULL CHECK (role IN ('owner', 'editor', 'viewer')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (team_id, user_id)
);

CREATE TABLE team_invites (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  team_id UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  email TEXT NOT NULL,
  role TEXT NOT NULL CHECK (role IN ('editor', 'viewer')),
  token_hash TEXT NOT NULL UNIQUE,
  invited_by UUID NOT NULL REFERENCES users(id),
  accepted_by UUID REFERENCES users(id),
  expires_at TIMESTAMPTZ NOT NULL,
  accepted_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

## Template Tables

```sql
CREATE TABLE categories (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0,
  is_active BOOLEAN NOT NULL DEFAULT true,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE templates (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  category_id UUID NOT NULL REFERENCES categories(id),
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  description TEXT,
  initial_page_data JSONB NOT NULL,
  preview_html TEXT,
  sort_order INTEGER NOT NULL DEFAULT 0,
  is_active BOOLEAN NOT NULL DEFAULT true,
  created_by UUID REFERENCES users(id),
  updated_by UUID REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

## Page And Folder Tables

```sql
CREATE TABLE folders (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  team_id UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  created_by UUID NOT NULL REFERENCES users(id),
  updated_by UUID REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);

CREATE TABLE pages (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  team_id UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  template_id UUID REFERENCES templates(id) ON DELETE SET NULL,
  title TEXT NOT NULL,
  page_data JSONB NOT NULL,
  page_data_version INTEGER NOT NULL DEFAULT 1,
  preview_html TEXT,
  published_slug TEXT UNIQUE,
  published_at TIMESTAMPTZ,
  created_by UUID NOT NULL REFERENCES users(id),
  updated_by UUID REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);

CREATE TABLE folder_pages (
  folder_id UUID NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
  page_id UUID NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
  sort_order INTEGER NOT NULL DEFAULT 0,
  added_by UUID NOT NULL REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (folder_id, page_id)
);

CREATE TABLE page_publish_events (
  id BIGSERIAL PRIMARY KEY,
  page_id UUID NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
  event_type TEXT NOT NULL CHECK (event_type IN ('publish', 'unpublish')),
  slug TEXT,
  created_by UUID NOT NULL REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE page_versions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  page_id UUID NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
  version_number BIGINT NOT NULL,
  page_data JSONB NOT NULL,
  created_by UUID REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (page_id, version_number)
);
```

## Collaboration Tables

```sql
CREATE TABLE page_collaboration_states (
  page_id UUID PRIMARY KEY REFERENCES pages(id) ON DELETE CASCADE,
  provider TEXT NOT NULL DEFAULT 'yjs',
  state BYTEA NOT NULL,
  state_version BIGINT NOT NULL DEFAULT 0,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE page_collaboration_updates (
  id BIGSERIAL PRIMARY KEY,
  page_id UUID NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
  user_id UUID NOT NULL REFERENCES users(id),
  provider TEXT NOT NULL DEFAULT 'yjs',
  update_data BYTEA NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE page_presence_events (
  id BIGSERIAL PRIMARY KEY,
  page_id UUID NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
  user_id UUID NOT NULL REFERENCES users(id),
  connection_id TEXT NOT NULL,
  event_type TEXT NOT NULL CHECK (event_type IN ('join', 'leave', 'heartbeat')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

Presence can be served from in-memory room state for live UX. The table is only for debugging/audit if needed; it is not required for rendering the active editor list.

## Recommended Indexes

```sql
CREATE INDEX idx_sessions_user_expires ON sessions(user_id, expires_at);
CREATE INDEX idx_team_members_user ON team_members(user_id);
CREATE INDEX idx_team_invites_email ON team_invites(email);
CREATE INDEX idx_categories_active_sort ON categories(is_active, sort_order);
CREATE INDEX idx_templates_category_active_sort ON templates(category_id, is_active, sort_order);
CREATE INDEX idx_folders_team_active ON folders(team_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_pages_team_active_updated ON pages(team_id, updated_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_pages_published_slug ON pages(published_slug) WHERE published_at IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX idx_folder_pages_page ON folder_pages(page_id);
CREATE INDEX idx_folder_pages_folder_sort ON folder_pages(folder_id, sort_order);
CREATE INDEX idx_page_versions_page_version ON page_versions(page_id, version_number DESC);
CREATE INDEX idx_collaboration_updates_page_id ON page_collaboration_updates(page_id, id);
CREATE INDEX idx_page_publish_events_page_created ON page_publish_events(page_id, created_at DESC);
```

## Integrity Rules

```sql
CREATE OR REPLACE FUNCTION ensure_team_owner_member()
RETURNS TRIGGER AS $$
DECLARE
  expected_owner UUID;
BEGIN
  IF NEW.role = 'owner' THEN
    SELECT owner_user_id INTO expected_owner FROM teams WHERE id = NEW.team_id;
    IF expected_owner IS DISTINCT FROM NEW.user_id THEN
      RAISE EXCEPTION 'team_members owner must match teams.owner_user_id';
    END IF;
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_team_members_owner_consistency
BEFORE INSERT OR UPDATE ON team_members
FOR EACH ROW EXECUTE FUNCTION ensure_team_owner_member();

CREATE OR REPLACE FUNCTION ensure_team_owner_membership()
RETURNS TRIGGER AS $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM team_members
    WHERE team_id = NEW.id
      AND user_id = NEW.owner_user_id
      AND role = 'owner'
  ) THEN
    RAISE EXCEPTION 'teams.owner_user_id must have a matching team_members owner row';
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE CONSTRAINT TRIGGER trg_teams_owner_membership
AFTER INSERT OR UPDATE OF owner_user_id ON teams
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION ensure_team_owner_membership();
```

## Notes

- Soft delete pages and folders to support recovery and avoid breaking collaboration history.
- Keep admin delete for categories/templates as deactivate by default.
- Store `updated_by` on pages so list views can show “updated by whom” without loading audit tables.
- `pages.title` is the source of truth. `page_data` should not contain a separate title field in the backend contract; legacy imports copy `page_data.title` into `pages.title`.
- `pages.preview_html` is generated from `page_data` and stored as a cache for list previews and public rendering.
- A page can appear in multiple folders through `folder_pages`.
- `teams.owner_user_id` enforces the requirement that each user can own/manage only one team.
- `team_members` owner rows must match `teams.owner_user_id`; enforce this with a trigger because it depends on another table.
- Public pages are active when `published_at IS NOT NULL` and `deleted_at IS NULL`; unpublish clears `published_at` and records an event in `page_publish_events`.
- `page_versions` are snapshotted on explicit save and publish for MVP. Retention policy is TBD.
