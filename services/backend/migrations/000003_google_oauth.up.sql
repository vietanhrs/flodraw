BEGIN;

CREATE TABLE oauth_states (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  provider TEXT NOT NULL,
  state_hash TEXT NOT NULL UNIQUE,
  return_url TEXT NOT NULL,
  invite_token_hash TEXT,
  expires_at TIMESTAMPTZ NOT NULL,
  consumed_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_oauth_states_provider_state ON oauth_states(provider, state_hash);
CREATE INDEX idx_oauth_states_expires ON oauth_states(expires_at);

COMMIT;
