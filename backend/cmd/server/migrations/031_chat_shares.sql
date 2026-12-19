CREATE TABLE IF NOT EXISTS chat_shares (
  id uuid PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  conversation_id uuid REFERENCES ai_chats(id) ON DELETE CASCADE,
  token_hash text UNIQUE NOT NULL,
  report jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL DEFAULT now() + interval '168 hours'
);
CREATE INDEX IF NOT EXISTS chat_shares_owner ON chat_shares(user_id,created_at DESC);
CREATE INDEX IF NOT EXISTS chat_shares_expiry ON chat_shares(expires_at);
