ALTER TABLE ai_chats ADD COLUMN IF NOT EXISTS turn_id uuid,
                     ADD COLUMN IF NOT EXISTS turn_until timestamptz;
