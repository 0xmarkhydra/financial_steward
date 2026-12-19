-- Older browser and bearer sessions shared a storage format. Assign opaque
-- revocation IDs without guessing the platform or rotating credentials.
UPDATE sessions SET device_id=gen_random_uuid()
WHERE device_id IS NULL AND expires_at>now();
