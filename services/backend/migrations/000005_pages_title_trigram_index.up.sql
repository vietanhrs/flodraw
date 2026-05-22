-- GIN trigram index on pages.title to make the `?q=` substring filter
-- in /v1/pages cheap. The query is:
--
--     ... AND pages.title ILIKE $N
--
-- with $N = '%<query>%'. Without a trigram index Postgres falls back to
-- a sequential scan over the per-team page slice; with one, the
-- ILIKE collapses to an index range scan via gin_trgm_ops.
--
-- The index is partial on deleted_at IS NULL because soft-deleted
-- rows never participate in the user-facing list.

BEGIN;

CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX idx_pages_title_trgm
  ON pages USING gin (title gin_trgm_ops)
  WHERE deleted_at IS NULL;

COMMIT;
