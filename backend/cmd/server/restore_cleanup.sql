-- Offline restored copy only. Run after migration, before attaching the API.
DO $$
BEGIN
  IF current_setting('cu.restore_target', true) IS DISTINCT FROM current_database() THEN
    RAISE EXCEPTION 'Set cu.restore_target to the isolated destination database name first';
  END IF;
  -- Also cascades to push devices, challenges, recovery and queued deliveries.
  DELETE FROM sessions;
  DELETE FROM email_codes;
  DELETE FROM auth_limits;
  DELETE FROM mcp_oauth_tokens;
  DELETE FROM mcp_oauth_codes;
  DELETE FROM mcp_oauth_pending;
END $$;
