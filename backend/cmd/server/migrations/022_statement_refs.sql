CREATE TABLE IF NOT EXISTS statement_refs (
    user_id UUID NOT NULL REFERENCES financial_states(user_id) ON DELETE CASCADE,
    ref_hash TEXT NOT NULL CHECK (length(ref_hash)=64),
    transaction_id TEXT NOT NULL,
    PRIMARY KEY (user_id,ref_hash),
    UNIQUE (user_id,transaction_id)
);
