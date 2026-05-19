-- Initial flodraw schema. Mirrors docs/database-schema.md.
-- All DDL runs in a single transaction so a syntax error rolls back cleanly.

BEGIN;

------------------------------------------------------------------------------
-- Extensions
------------------------------------------------------------------------------
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS citext;

------------------------------------------------------------------------------
-- Core
------------------------------------------------------------------------------
CREATE TABLE users (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  email CITEXT NOT NULL UNIQUE,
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
  email CITEXT,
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

CREATE TABLE email_verification_tokens (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  email CITEXT NOT NULL,
  token_hash TEXT NOT NULL UNIQUE,
  pending_invite_token_hash TEXT,
  expires_at TIMESTAMPTZ NOT NULL,
  consumed_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE admins (
  user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  created_by UUID REFERENCES users(id)
);

------------------------------------------------------------------------------
-- Teams
------------------------------------------------------------------------------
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
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (team_id, user_id)
);

CREATE TABLE team_invites (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  team_id UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  email CITEXT NOT NULL,
  role TEXT NOT NULL CHECK (role IN ('editor', 'viewer')),
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'declined', 'cancelled')),
  token_hash TEXT NOT NULL UNIQUE,
  invited_by UUID NOT NULL REFERENCES users(id),
  accepted_by UUID REFERENCES users(id),
  expires_at TIMESTAMPTZ NOT NULL,
  accepted_at TIMESTAMPTZ,
  declined_at TIMESTAMPTZ,
  cancelled_at TIMESTAMPTZ,
  last_sent_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

------------------------------------------------------------------------------
-- Templates
------------------------------------------------------------------------------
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
  initial_page_data_version INTEGER NOT NULL DEFAULT 1,
  preview_html TEXT,
  sort_order INTEGER NOT NULL DEFAULT 0,
  is_active BOOLEAN NOT NULL DEFAULT true,
  created_by UUID REFERENCES users(id),
  updated_by UUID REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

------------------------------------------------------------------------------
-- Pages and Folders
------------------------------------------------------------------------------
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
  published_slug TEXT,
  published_at TIMESTAMPTZ,
  created_by UUID NOT NULL REFERENCES users(id),
  updated_by UUID NOT NULL REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ,
  CHECK (published_at IS NULL OR published_slug IS NOT NULL)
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
  page_data_version INTEGER NOT NULL,
  created_by UUID NOT NULL REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (page_id, version_number)
);

------------------------------------------------------------------------------
-- Collaboration
------------------------------------------------------------------------------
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

------------------------------------------------------------------------------
-- Indexes
------------------------------------------------------------------------------
CREATE INDEX idx_sessions_user_expires ON sessions(user_id, expires_at);
CREATE INDEX idx_email_verification_tokens_user ON email_verification_tokens(user_id, expires_at);
CREATE INDEX idx_team_members_user ON team_members(user_id);
CREATE INDEX idx_team_invites_email ON team_invites(email);
CREATE UNIQUE INDEX idx_team_invites_open_email ON team_invites(team_id, email) WHERE status = 'pending';
CREATE INDEX idx_categories_active_sort ON categories(is_active, sort_order);
CREATE INDEX idx_templates_category_active_sort ON templates(category_id, is_active, sort_order);
CREATE INDEX idx_folders_team_active ON folders(team_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_pages_team_active_updated ON pages(team_id, updated_at DESC) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX idx_pages_published_slug ON pages(published_slug) WHERE published_at IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX idx_folder_pages_page ON folder_pages(page_id);
CREATE INDEX idx_folder_pages_folder_sort ON folder_pages(folder_id, sort_order);
CREATE INDEX idx_page_versions_page_version ON page_versions(page_id, version_number DESC);
CREATE INDEX idx_collaboration_updates_page_id ON page_collaboration_updates(page_id, id);
CREATE INDEX idx_page_publish_events_page_created ON page_publish_events(page_id, created_at DESC);

------------------------------------------------------------------------------
-- Integrity triggers
------------------------------------------------------------------------------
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

CREATE OR REPLACE FUNCTION protect_team_owner_member()
RETURNS TRIGGER AS $$
DECLARE
  current_owner UUID;
BEGIN
  IF (TG_OP = 'UPDATE' AND OLD.role = 'owner' AND NEW.role <> 'owner')
     OR (TG_OP = 'DELETE' AND OLD.role = 'owner') THEN
    SELECT owner_user_id INTO current_owner FROM teams WHERE id = OLD.team_id;
    IF current_owner = OLD.user_id THEN
      RAISE EXCEPTION 'cannot demote/remove owner member while teams.owner_user_id still points to this user';
    END IF;
  END IF;
  RETURN COALESCE(NEW, OLD);
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_team_members_owner_protect
BEFORE UPDATE OR DELETE ON team_members
FOR EACH ROW EXECUTE FUNCTION protect_team_owner_member();

CREATE OR REPLACE FUNCTION ensure_team_owner_membership()
RETURNS TRIGGER AS $$
DECLARE
  owner_count INTEGER;
BEGIN
  SELECT count(*) INTO owner_count
    FROM team_members
    WHERE team_id = NEW.id
      AND role = 'owner';
  IF owner_count <> 1 OR NOT EXISTS (
    SELECT 1 FROM team_members
    WHERE team_id = NEW.id
      AND user_id = NEW.owner_user_id
      AND role = 'owner'
  ) THEN
    RAISE EXCEPTION 'teams.owner_user_id must have exactly one matching team_members owner row';
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE CONSTRAINT TRIGGER trg_teams_owner_membership
AFTER INSERT OR UPDATE OF owner_user_id ON teams
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION ensure_team_owner_membership();

CREATE OR REPLACE FUNCTION ensure_folder_page_same_team()
RETURNS TRIGGER AS $$
DECLARE
  folder_team UUID;
  page_team UUID;
BEGIN
  SELECT team_id INTO folder_team FROM folders WHERE id = NEW.folder_id AND deleted_at IS NULL;
  SELECT team_id INTO page_team FROM pages WHERE id = NEW.page_id AND deleted_at IS NULL;
  -- A missing parent (soft-deleted or absent) leaves the variable NULL.
  -- NULL IS DISTINCT FROM NULL evaluates to FALSE, so we cannot rely on
  -- IS DISTINCT FROM alone: it would let a folder_pages row through when
  -- both parents are soft-deleted. Require both parents present.
  IF folder_team IS NULL OR page_team IS NULL OR folder_team <> page_team THEN
    RAISE EXCEPTION 'folder_pages folder and page must belong to the same active team';
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_folder_pages_same_team
BEFORE INSERT OR UPDATE ON folder_pages
FOR EACH ROW EXECUTE FUNCTION ensure_folder_page_same_team();

COMMIT;
