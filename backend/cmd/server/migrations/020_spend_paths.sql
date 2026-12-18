-- Existing indexes rebuild on next use. Preserve user reminders and their alert dates.
ALTER TABLE spend_items ADD COLUMN IF NOT EXISTS path TEXT[];
ALTER TABLE spend_index ADD COLUMN IF NOT EXISTS path_version INTEGER NOT NULL DEFAULT 0;
