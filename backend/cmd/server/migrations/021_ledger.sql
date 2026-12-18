CREATE TABLE IF NOT EXISTS ledger_checkpoint (
  user_id UUID PRIMARY KEY REFERENCES financial_states(user_id) ON DELETE CASCADE,
  revision BIGINT NOT NULL CHECK (revision >= 0)
);

CREATE TABLE IF NOT EXISTS ledger_pairs (
  user_id UUID NOT NULL REFERENCES financial_states(user_id) ON DELETE CASCADE,
  revision BIGINT NOT NULL CHECK (revision >= 0),
  source TEXT NOT NULL,
  kind TEXT NOT NULL,
  record_id TEXT NOT NULL,
  part TEXT NOT NULL,
  day DATE NOT NULL,
  debit TEXT NOT NULL,
  credit TEXT NOT NULL,
  amount BIGINT NOT NULL CHECK (amount BETWEEN 1 AND 9000000000000000),
  currency TEXT NOT NULL DEFAULT 'VND' CHECK (currency = 'VND'),
  reversal BOOLEAN NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, revision, kind, record_id, part, reversal)
);
CREATE INDEX IF NOT EXISTS ledger_user_day ON ledger_pairs(user_id,day);
