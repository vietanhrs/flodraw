-- Reverse of 000001_init.up.sql.
-- Tables are dropped with CASCADE so foreign keys, triggers, and indexes
-- come down with them. Trigger functions are dropped after, in reverse
-- order of creation.

BEGIN;

-- Collaboration
DROP TABLE IF EXISTS page_presence_events CASCADE;
DROP TABLE IF EXISTS page_collaboration_updates CASCADE;
DROP TABLE IF EXISTS page_collaboration_states CASCADE;

-- Pages and Folders
DROP TABLE IF EXISTS page_versions CASCADE;
DROP TABLE IF EXISTS page_publish_events CASCADE;
DROP TABLE IF EXISTS folder_pages CASCADE;
DROP TABLE IF EXISTS pages CASCADE;
DROP TABLE IF EXISTS folders CASCADE;

-- Templates
DROP TABLE IF EXISTS templates CASCADE;
DROP TABLE IF EXISTS categories CASCADE;

-- Teams
DROP TABLE IF EXISTS team_invites CASCADE;
DROP TABLE IF EXISTS team_members CASCADE;
DROP TABLE IF EXISTS teams CASCADE;

-- Core
DROP TABLE IF EXISTS admins CASCADE;
DROP TABLE IF EXISTS email_verification_tokens CASCADE;
DROP TABLE IF EXISTS sessions CASCADE;
DROP TABLE IF EXISTS user_identities CASCADE;
DROP TABLE IF EXISTS users CASCADE;

-- Trigger functions (extensions are left in place; other consumers may use them)
DROP FUNCTION IF EXISTS ensure_folder_page_same_team();
DROP FUNCTION IF EXISTS ensure_team_owner_membership();
DROP FUNCTION IF EXISTS protect_team_owner_member();
DROP FUNCTION IF EXISTS ensure_team_owner_member();

COMMIT;
