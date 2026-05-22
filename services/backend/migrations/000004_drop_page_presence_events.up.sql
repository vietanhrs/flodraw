-- Drop the dead page_presence_events table. It was scaffolded in
-- 0001_init for a future "presence audit log" feature that never
-- shipped — the realtime hub keeps presence purely in-memory and never
-- writes here. Nothing reads from it either, so the only thing the
-- table did was add another TRUNCATE target to the test harness.
--
-- If a future feature wants a persisted presence audit, re-introduce
-- the table in a fresh migration with the actual write/read paths in
-- the same change.

BEGIN;

DROP TABLE IF EXISTS page_presence_events;

COMMIT;
