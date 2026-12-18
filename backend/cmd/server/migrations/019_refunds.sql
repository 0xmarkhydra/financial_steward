ALTER TABLE spend_items ADD COLUMN IF NOT EXISTS is_refund boolean NOT NULL DEFAULT false;
