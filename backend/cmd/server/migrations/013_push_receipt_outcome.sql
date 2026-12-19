ALTER TABLE push_receipts ADD COLUMN IF NOT EXISTS session_hash TEXT;
ALTER TABLE push_receipts ADD COLUMN IF NOT EXISTS claim_generation BIGINT;
ALTER TABLE push_receipts ADD COLUMN IF NOT EXISTS outcome TEXT CHECK (outcome IN ('accepted','rejected','unknown'));
ALTER TABLE push_receipts ADD COLUMN IF NOT EXISTS response_status INTEGER;

UPDATE push_receipts p SET session_hash=q.session_hash, claim_generation=q.claim_generation,
  outcome=q.outcome, response_status=q.response_status
FROM push_queue q
WHERE p.reminder_id=q.reminder_id AND p.revision=q.revision AND p.occurrence=q.occurrence AND p.environment=q.environment
  AND p.token_hash=encode(sha256(convert_to(q.token,'UTF8')),'hex')
  AND q.started_at IS NOT NULL AND p.session_hash IS NULL;
