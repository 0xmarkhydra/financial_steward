ALTER TABLE users ADD COLUMN IF NOT EXISTS proactive boolean NOT NULL DEFAULT true;
CREATE TABLE IF NOT EXISTS proactive_messages (
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  day DATE NOT NULL,
  slot TEXT NOT NULL,
  sent BOOLEAN NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, day, slot)
)
