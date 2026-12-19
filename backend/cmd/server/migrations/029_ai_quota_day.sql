-- Shorten legacy 24-hour windows only, keeping all usage and the global cost cap.
UPDATE ai_request_quota
SET reset_at = (date_trunc('day', now() AT TIME ZONE 'Asia/Ho_Chi_Minh') + interval '1 day') AT TIME ZONE 'Asia/Ho_Chi_Minh'
WHERE reset_at > (date_trunc('day', now() AT TIME ZONE 'Asia/Ho_Chi_Minh') + interval '1 day') AT TIME ZONE 'Asia/Ho_Chi_Minh';
