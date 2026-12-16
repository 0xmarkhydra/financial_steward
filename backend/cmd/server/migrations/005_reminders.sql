CREATE TABLE IF NOT EXISTS reminders (
  id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  due_at TIMESTAMPTZ NOT NULL,
  time_zone TEXT NOT NULL,
  revision BIGINT NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_reminders_user_id ON reminders(user_id, id);
CREATE TABLE IF NOT EXISTS reminder_requests (
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  request_key TEXT NOT NULL,
  fingerprint TEXT,
  reminder_id UUID NOT NULL,
  PRIMARY KEY (user_id, request_key)
);
