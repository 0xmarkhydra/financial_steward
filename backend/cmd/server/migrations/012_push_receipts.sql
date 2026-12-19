CREATE TABLE IF NOT EXISTS push_receipts (
  reminder_id UUID NOT NULL REFERENCES reminders(id) ON DELETE CASCADE,
  revision BIGINT NOT NULL,
  token_hash TEXT NOT NULL,
  environment TEXT NOT NULL,
  PRIMARY KEY (reminder_id, revision, token_hash, environment)
);

-- This backfill runs on every startup, including after monthly delivery is enabled.
ALTER TABLE push_queue ADD COLUMN IF NOT EXISTS occurrence INTEGER NOT NULL DEFAULT 0;
ALTER TABLE push_receipts ADD COLUMN IF NOT EXISTS occurrence INTEGER NOT NULL DEFAULT 0;

INSERT INTO push_receipts(reminder_id, revision, occurrence, token_hash, environment)
SELECT reminder_id, revision, occurrence, encode(sha256(convert_to(token, 'UTF8')), 'hex'), environment
FROM push_queue WHERE started_at IS NOT NULL
ON CONFLICT DO NOTHING;
