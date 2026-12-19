CREATE TABLE IF NOT EXISTS auth_limits (
  bucket text PRIMARY KEY,
  attempts integer NOT NULL,
  expires_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS auth_limits_expiry ON auth_limits (expires_at);
