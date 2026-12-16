ALTER TABLE push_queue ADD COLUMN IF NOT EXISTS outcome TEXT CHECK (outcome IN ('accepted','rejected','unknown'));
ALTER TABLE push_queue ADD COLUMN IF NOT EXISTS response_status INTEGER;
