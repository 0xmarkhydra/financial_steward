ALTER TABLE sessions
  ADD COLUMN IF NOT EXISTS retry_hash text,
  ADD COLUMN IF NOT EXISTS retry_nonce text;
CREATE UNIQUE INDEX IF NOT EXISTS sessions_retry ON sessions(retry_hash) WHERE retry_hash IS NOT NULL;
