-- Provider the user allowed to read the book in the background. Empty: never.
ALTER TABLE users ADD COLUMN IF NOT EXISTS agent_ai TEXT NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS agent_checks (
  user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  revision BIGINT NOT NULL,
  day DATE NOT NULL,
  runs INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS agent_notes (
  id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  message TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  pushed_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS agent_notes_by_user ON agent_notes(user_id, created_at DESC)
