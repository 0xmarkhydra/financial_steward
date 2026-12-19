-- Offline restored copy only. Run after migration, before attaching the API.
DO $$
BEGIN
  IF current_setting('cu.restore_target', true) IS DISTINCT FROM current_database() THEN
    RAISE EXCEPTION 'Set cu.restore_target to the isolated destination database name first';
  END IF;
  -- Only explicit, verified deletions. An incomplete export must never
  -- implicitly authorize removing a user from a restored copy.
  LOCK TABLE public.users IN ACCESS EXCLUSIVE MODE;
  DELETE FROM public.users u USING pg_temp.confirmed_deletions d WHERE u.id=d.id;
  IF EXISTS (
    SELECT 1 FROM pg_temp.restored_accounts r
    FULL JOIN pg_temp.active_accounts a USING (id)
    WHERE r.id IS NULL OR a.id IS NULL OR r.fingerprint IS DISTINCT FROM a.fingerprint
  ) THEN
    RAISE EXCEPTION 'Account set or credentials differ from trusted source; keep destination offline';
  END IF;
  -- Also cascades to push devices, challenges, recovery and queued deliveries.
  DELETE FROM chat_shares;
  DELETE FROM sessions;
  DELETE FROM email_codes;
  DELETE FROM auth_limits;
  DELETE FROM mcp_oauth_tokens;
  DELETE FROM mcp_oauth_codes;
  DELETE FROM mcp_oauth_pending;
END $$;
