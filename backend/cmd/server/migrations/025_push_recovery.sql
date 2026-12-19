CREATE TABLE IF NOT EXISTS push_recovery (
  session_hash TEXT PRIMARY KEY REFERENCES sessions(token_hash) ON DELETE CASCADE
);
