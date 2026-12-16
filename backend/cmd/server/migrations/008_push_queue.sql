CREATE TABLE IF NOT EXISTS push_queue (
  reminder_id UUID NOT NULL REFERENCES reminders(id) ON DELETE CASCADE,
  revision BIGINT NOT NULL,
  token TEXT NOT NULL,
  environment TEXT NOT NULL,
  session_hash TEXT NOT NULL REFERENCES sessions(token_hash) ON DELETE CASCADE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (reminder_id, revision, token, environment),
  FOREIGN KEY (token, environment) REFERENCES push_devices(token, environment) ON DELETE CASCADE
);
