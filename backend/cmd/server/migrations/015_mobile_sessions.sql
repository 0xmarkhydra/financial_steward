ALTER TABLE sessions
  ADD COLUMN IF NOT EXISTS access_hash TEXT,
  ADD COLUMN IF NOT EXISTS access_expires_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS refresh_hash TEXT,
  ADD COLUMN IF NOT EXISTS device TEXT,
  ADD COLUMN IF NOT EXISTS device_id UUID;

CREATE UNIQUE INDEX IF NOT EXISTS sessions_access ON sessions(access_hash) WHERE access_hash IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS sessions_refresh ON sessions(refresh_hash) WHERE refresh_hash IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS sessions_device ON sessions(device_id) WHERE device_id IS NOT NULL;

CREATE OR REPLACE RULE revoke_changed_password AS ON UPDATE TO users
  WHERE OLD.password_hash IS DISTINCT FROM NEW.password_hash
  DO ALSO DELETE FROM sessions WHERE user_id = OLD.id;
