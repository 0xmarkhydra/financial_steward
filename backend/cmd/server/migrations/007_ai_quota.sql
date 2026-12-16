CREATE TABLE IF NOT EXISTS ai_request_quota (
  user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  requests INTEGER NOT NULL CHECK (requests > 0),
  reset_at TIMESTAMPTZ NOT NULL
);
CREATE TABLE IF NOT EXISTS ai_global_quota (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  requests INTEGER NOT NULL CHECK (requests > 0),
  reset_at TIMESTAMPTZ NOT NULL
);
