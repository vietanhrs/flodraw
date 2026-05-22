-- Roll back the trigram index. Leave the pg_trgm extension installed
-- since dropping an extension that other migrations may have come to
-- depend on (e.g. a future search feature) is more disruptive than the
-- ~few-KB cost of leaving it loaded.

BEGIN;

DROP INDEX IF EXISTS idx_pages_title_trgm;

COMMIT;
