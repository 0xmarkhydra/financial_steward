ALTER TABLE users ADD COLUMN IF NOT EXISTS provider TEXT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS subject TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS social_identity ON users(provider,subject);
CREATE TABLE IF NOT EXISTS used_id_tokens (
 digest TEXT PRIMARY KEY,
 expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS used_id_tokens_expiry ON used_id_tokens(expires_at);
