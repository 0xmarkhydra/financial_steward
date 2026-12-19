ALTER TABLE push_devices ADD COLUMN IF NOT EXISTS remote_since TIMESTAMPTZ;
CREATE UNIQUE INDEX IF NOT EXISTS one_remote_per_session ON push_devices(session_hash)
  WHERE remote_since IS NOT NULL;

CREATE TABLE IF NOT EXISTS push_challenges (
  session_hash TEXT PRIMARY KEY REFERENCES sessions(token_hash) ON DELETE CASCADE,
  token TEXT NOT NULL,
  environment TEXT NOT NULL CHECK (environment IN ('sandbox','production')),
  proof_hash TEXT NOT NULL,
  issued_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS push_challenges_token ON push_challenges(token,environment);
