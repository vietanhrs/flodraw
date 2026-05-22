-- Re-create the page_presence_events table at the shape it had in
-- 0001_init so a `migrate down 1` returns the schema to its prior
-- state.

BEGIN;

CREATE TABLE IF NOT EXISTS page_presence_events (
  id BIGSERIAL PRIMARY KEY,
  page_id UUID NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
  user_id UUID NOT NULL REFERENCES users(id),
  connection_id TEXT NOT NULL,
  event_type TEXT NOT NULL CHECK (event_type IN ('join', 'leave', 'heartbeat')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMIT;
