CREATE TABLE IF NOT EXISTS mcp_write_receipts (
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 request_key TEXT NOT NULL,
 fingerprint TEXT NOT NULL,
 result JSONB NOT NULL,
 PRIMARY KEY(user_id, request_key)
);
