DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_constraint WHERE conrelid='push_queue'::regclass
             AND contype='p' AND cardinality(conkey)=4) THEN
    ALTER TABLE push_queue DROP CONSTRAINT push_queue_pkey,
      ADD PRIMARY KEY (reminder_id,revision,token,environment,occurrence);
    ALTER TABLE push_receipts DROP CONSTRAINT push_receipts_pkey,
      ADD PRIMARY KEY (reminder_id,revision,token_hash,environment,occurrence);
  END IF;
END $$;

-- Always add whole months to the original local date, never to a clamped February date.
CREATE OR REPLACE FUNCTION reminder_occurrence(anchor timestamptz, n integer)
RETURNS timestamptz LANGUAGE sql STABLE STRICT AS $$
  SELECT ((anchor AT TIME ZONE 'Asia/Ho_Chi_Minh') + make_interval(months => n))
         AT TIME ZONE 'Asia/Ho_Chi_Minh'
$$;

-- The five-minute delivery window can straddle midnight on the first.
CREATE OR REPLACE FUNCTION due_push_occurrences(anchor timestamptz, monthly boolean, as_of timestamptz)
RETURNS SETOF integer LANGUAGE sql STABLE STRICT AS $$
  WITH local_time AS (
    SELECT anchor AT TIME ZONE 'Asia/Ho_Chi_Minh' AS start_time,
           as_of AT TIME ZONE 'Asia/Ho_Chi_Minh' AS local_now
  ), offsets AS (
    SELECT CASE WHEN monthly THEN ((extract(year from local_now)-extract(year from start_time))*12
      + extract(month from local_now)-extract(month from start_time))::int ELSE 0 END AS m
    FROM local_time
  )
  SELECT n FROM offsets, generate_series(greatest(0,m-1),m) n
  WHERE reminder_occurrence(anchor,n) BETWEEN as_of-interval '5 minutes' AND as_of
$$;
