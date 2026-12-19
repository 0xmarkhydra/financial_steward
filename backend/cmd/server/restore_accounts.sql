-- Run on the trusted, frozen source and the isolated destination.
-- Keep raw credentials, provider subjects and email addresses out of the export.
CREATE TEMP VIEW restored_accounts AS
SELECT id, encode(sha256(convert_to(jsonb_build_array(
  id, email, password_hash, provider, subject, extract(epoch FROM email_verified_at)
)::text, 'UTF8')), 'hex') AS fingerprint
FROM public.users;
